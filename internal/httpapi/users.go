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
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/jobs"
)

const usersPerPage = 50

type user struct {
	CustomRoleID *int64    `json:"custom_role_id"`
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	Disabled     bool      `json:"disabled"`
	Invited      bool      `json:"invited"`
	CreatedAt    time.Time `json:"created_at"`
	// Manager is the person this user reports to.
	Manager *manager `json:"manager"`
}

type manager struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// invited says whether someone has never been able to sign in.
func invited(u store.User) bool { return u.PasswordHash == nil && u.SsoSubject == nil }

func toUser(u store.User, managerName string) user {
	out := user{u.CustomRoleID, u.ID, u.Email, u.Name, u.Role, u.DisabledAt != nil, invited(u), u.CreatedAt, nil}
	if u.ManagerID != nil {
		out.Manager = &manager{*u.ManagerID, managerName}
	}
	return out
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
	var rows []store.ListUsersRow
	if q := search(r); q == "" {
		rows, err = s.q.ListUsers(r.Context(), store.ListUsersParams{BranchID: u.BranchID, AfterID: after, MaxRows: usersPerPage + 1})
	} else {
		var found []store.SearchUsersRow
		found, err = s.q.SearchUsers(r.Context(), store.SearchUsersParams{BranchID: u.BranchID, Query: q, AfterID: after, MaxRows: usersPerPage + 1})
		for _, f := range found {
			rows = append(rows, store.ListUsersRow(f))
		}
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
		out.Next = &rows[usersPerPage-1].User.ID
	}
	for _, row := range rows {
		out.Users = append(out.Users, toUser(row.User, row.ManagerName))
	}
	return reply(w, http.StatusOK, out)
}

// managerName returns the name of a new manager for someone, who may not exist yet. It must
// run while LockActiveAdmins holds its lock.
func managerName(r *http.Request, q *store.Queries, branch, person int64, id *int64) (string, error) {
	if id == nil {
		return "", nil
	}
	m, err := q.UserInBranch(r.Context(), store.UserInBranchParams{ID: *id, BranchID: branch})
	if err != nil {
		return "", err
	}
	if m.DisabledAt != nil {
		return "", errInvalid
	}
	loop, err := q.ReportsTo(r.Context(), store.ReportsToParams{UserID: m.ID, ManagerID: person})
	if err == nil && (loop || m.ID == person) {
		err = errManagerLoop
	}
	return m.Name, err
}

func (s *server) createUser(w http.ResponseWriter, r *http.Request, actor store.User) error {
	in, err := decode[struct {
		Email, Name, Role, Locale string
		CustomRoleID              *int64 `json:"custom_role_id"`
		ManagerID                 *int64 `json:"manager_id"`
	}](r)
	if err != nil {
		return err
	}
	email, emailOK := auth.NormalizeEmail(in.Email)
	name, nameOK := cleanName(in.Name)
	if !emailOK || !nameOK || !auth.Role(in.Role).Valid() || !validLocale(in.Locale) {
		return errInvalid
	}
	var created store.User
	var boss string
	// The user and the invitation are saved together, so neither can exist without the other.
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		var err error
		if boss, err = managerName(r, q, actor.BranchID, 0, in.ManagerID); err != nil {
			return err
		}
		created, err = q.CreateUser(r.Context(), store.CreateUserParams{
			BranchID: actor.BranchID, Email: email, Name: name, Role: in.Role, Locale: in.Locale, ManagerID: in.ManagerID,
		})
		if err != nil {
			return err
		}
		if in.CustomRoleID != nil {
			if err := grantRole(r, q, &created, in.CustomRoleID); err != nil {
				return err
			}
		}
		if err := c.Queue(r.Context(), []river.InsertManyParams{{Args: jobs.PasswordEmailArgs{Email: email, Invite: true}}}); err != nil {
			return err
		}
		c.UsersCreated([]int64{created.ID})
		return logEvent(r.Context(), q, actor, "user.created", name, details{"email": email, "role": in.Role, "custom_role_id": created.CustomRoleID})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "users_email_key" {
		return errEmailTaken
	}
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, toUser(created, boss))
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
		if invited(u) {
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
		Name, Role   *string
		CustomRoleID optional[int64] `json:"custom_role_id"`
		Disabled     *bool
		ManagerID    optional[int64] `json:"manager_id"`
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
	var boss string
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
		update := store.UpdateUserParams{ID: id, BranchID: actor.BranchID, Name: name, Role: *in.Role, Disabled: *in.Disabled, ManagerID: before.ManagerID}
		newManager := in.ManagerID.Given && !equal(in.ManagerID.Value, before.ManagerID)
		if newManager {
			update.ManagerID = in.ManagerID.Value
			boss, err = managerName(r, q, actor.BranchID, id, update.ManagerID)
		} else if before.ManagerID != nil {
			var m store.User
			m, err = q.UserInBranch(r.Context(), store.UserInBranchParams{ID: *before.ManagerID, BranchID: actor.BranchID})
			boss = m.Name
		}
		if err != nil {
			return err
		}
		if updated, err = q.UpdateUser(r.Context(), update); err != nil {
			return err
		}
		if !staysAdmin && before.Role == string(auth.Admin) {
			if err := q.RevokeOwnerKeys(r.Context(), id); err != nil {
				return err
			}
		}
		changes := userChanges(before, updated)
		if in.CustomRoleID.Given && !equal(in.CustomRoleID.Value, before.CustomRoleID) {
			if err := grantRole(r, q, &updated, in.CustomRoleID.Value); err != nil {
				return err
			}
			changes["custom_role_id"] = in.CustomRoleID.Value
		}
		if newManager {
			changes["manager"] = boss
		}
		if err := logEvent(r.Context(), q, actor, "user.updated", updated.Name, changes); err != nil {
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
	return reply(w, http.StatusOK, toUser(updated, boss))
}

func equal[T comparable](a, b *T) bool { return a == b || (a != nil && b != nil && *a == *b) }
