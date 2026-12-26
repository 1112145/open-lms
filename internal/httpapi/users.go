package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/jobs"
)

const usersPerPage = 50

type user struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	Disabled  bool      `json:"disabled"`
	Invited   bool      `json:"invited"`
	CreatedAt time.Time `json:"created_at"`
}

func toUser(u store.User) user {
	return user{u.ID, u.Email, u.Name, u.Role, u.DisabledAt != nil, u.PasswordHash == nil, u.CreatedAt}
}

// cleanName returns the trimmed name, and false when it is empty, too long or has line breaks.
func cleanName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && utf8.RuneCountInString(s) <= 200 && !strings.ContainsAny(s, "\r\n\x00")
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request, u store.User) error {
	after, err := queryID(r, "after", 0)
	if err != nil {
		return err
	}
	var rows []store.User
	if q := search(r); q == "" {
		rows, err = s.q.ListUsers(r.Context(), store.ListUsersParams{BranchID: u.BranchID, AfterID: after, MaxRows: usersPerPage + 1})
	} else {
		rows, err = s.q.SearchUsers(r.Context(), store.SearchUsersParams{BranchID: u.BranchID, Query: q, AfterID: after, MaxRows: usersPerPage + 1})
	}
	if err != nil {
		return err
	}
	out := struct {
		Users []user `json:"users"`
		// Next is the value of "after" for the next page, or null on the last page.
		Next *int64 `json:"next"`
	}{Users: []user{}}
	if len(rows) > usersPerPage {
		rows = rows[:usersPerPage]
		out.Next = &rows[usersPerPage-1].ID
	}
	for _, row := range rows {
		out.Users = append(out.Users, toUser(row))
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) createUser(w http.ResponseWriter, r *http.Request, actor store.User) error {
	in, err := decode[struct{ Email, Name, Role, Locale string }](r)
	if err != nil {
		return err
	}
	email, emailOK := auth.NormalizeEmail(in.Email)
	name, nameOK := cleanName(in.Name)
	if !emailOK || !nameOK || !auth.Role(in.Role).Valid() || !validLocale(in.Locale) {
		return errInvalid
	}
	var created store.User
	// The user and the invitation are saved together, so neither can exist without the other.
	err = pgx.BeginFunc(r.Context(), s.pool, func(tx pgx.Tx) error {
		var err error
		created, err = s.q.WithTx(tx).CreateUser(r.Context(), store.CreateUserParams{
			BranchID: actor.BranchID, Email: email, Name: name, Role: in.Role, Locale: in.Locale,
		})
		if err != nil {
			return err
		}
		if _, err = s.jobs.InsertTx(r.Context(), tx, jobs.PasswordEmailArgs{Email: email, Invite: true}, nil); err != nil {
			return err
		}
		return logEvent(r.Context(), s.q.WithTx(tx), actor, "user.created", name, details{"email": email, "role": in.Role})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "users_email_key" {
		return errEmailTaken
	}
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, toUser(created))
}

// createPasswordLink gives an administrator the link that is normally sent by email, to pass on
// when email does not arrive or is not set up.
func (s *server) createPasswordLink(w http.ResponseWriter, r *http.Request, actor store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var out struct {
		Link      string    `json:"link"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		u, err := q.UserInBranch(r.Context(), store.UserInBranchParams{ID: id, BranchID: actor.BranchID})
		if err != nil {
			return err
		}
		if u.DisabledAt != nil {
			return errInvalid
		}
		life := jobs.ResetLinkLife
		if u.PasswordHash == nil {
			life = jobs.InviteLinkLife
		}
		if out.Link, out.ExpiresAt, err = jobs.PasswordLink(r.Context(), q, s.cfg, u, life); err != nil {
			return err
		}
		return logEvent(r.Context(), q, actor, "user.link_created", u.Name, nil)
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) updateUser(w http.ResponseWriter, r *http.Request, actor store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	// Pointers tell a missing field from an empty one, so a client that forgets "disabled"
	// does not enable the account.
	in, err := decode[struct {
		Name, Role *string
		Disabled   *bool
	}](r)
	if err != nil {
		return err
	}
	if in.Name == nil || in.Role == nil || in.Disabled == nil || !auth.Role(*in.Role).Valid() {
		return errInvalid
	}
	name, ok := cleanName(*in.Name)
	if !ok {
		return errInvalid
	}
	var updated store.User
	err = pgx.BeginFunc(r.Context(), s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		admins, err := q.LockActiveAdmins(r.Context(), actor.BranchID)
		if err != nil {
			return err
		}
		staysAdmin := auth.Role(*in.Role) == auth.Admin && !*in.Disabled
		if !staysAdmin && len(admins) == 1 && slices.Contains(admins, id) {
			return errLastAdmin
		}
		before, err := q.UserInBranch(r.Context(), store.UserInBranchParams{ID: id, BranchID: actor.BranchID})
		if err != nil {
			return err
		}
		updated, err = q.UpdateUser(r.Context(), store.UpdateUserParams{
			ID: id, BranchID: actor.BranchID, Name: name, Role: *in.Role, Disabled: *in.Disabled,
		})
		if err != nil {
			return err
		}
		if err := logEvent(r.Context(), q, actor, "user.updated", updated.Name, userChanges(before, updated)); err != nil {
			return err
		}
		if !*in.Disabled {
			return nil
		}
		return errors.Join(q.DeleteUserSessions(r.Context(), id), q.DeleteUserPasswordTokens(r.Context(), id))
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, toUser(updated))
}
