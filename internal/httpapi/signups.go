package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/jobs"
)

func (s *server) getSignupSettings(w http.ResponseWriter, r *http.Request, u store.User) error {
	row, err := s.q.SignupSettings(r.Context(), u.BranchID)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, struct {
		Open     bool     `json:"open"`
		Domains  []string `json:"domains"`
		Approval bool     `json:"approval"`
	}{row.SignupOpen, row.SignupDomains, row.SignupApproval})
}

func (s *server) setSignupSettings(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct {
		Open     *bool
		Domains  []string
		Approval *bool
	}](r)
	if err != nil {
		return err
	}
	if in.Open == nil || in.Approval == nil || in.Domains == nil || len(in.Domains) > 50 {
		return errInvalid
	}
	domains := []string{}
	for _, d := range in.Domains {
		d = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "@")
		if len(d) > 253 || !domainName.MatchString(d) || !strings.Contains(d, ".") || strings.Contains(d, ":") {
			return errBadDomain
		}
		if !slices.Contains(domains, d) {
			domains = append(domains, d)
		}
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		p := store.SetSignupSettingsParams{ID: u.BranchID, SignupOpen: *in.Open, SignupDomains: domains, SignupApproval: *in.Approval}
		if err := q.SetSignupSettings(r.Context(), p); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "signups.changed", "", nil)
	})
	if err != nil {
		return err
	}
	return s.getSignupSettings(w, r, u)
}

// maySignUp says whether someone with this address can create an account.
func maySignUp(b store.SignupSettingsRow, email string) error {
	if !b.SignupOpen {
		return errSignupClosed
	}
	_, domain, _ := strings.Cut(email, "@")
	if len(b.SignupDomains) > 0 && !slices.Contains(b.SignupDomains, domain) {
		return errSignupDomain
	}
	return nil
}

// signUp answers the same way whether or not the address has an account. Those who have one get
// a link to choose a new password instead.
func (s *server) signUp(w http.ResponseWriter, r *http.Request, _ store.User) error {
	in, err := decode[struct{ Name, Email, Locale string }](r)
	if err != nil {
		return err
	}
	email, emailOK := auth.NormalizeEmail(in.Email)
	name, nameOK := cleanName(in.Name)
	if !emailOK || !nameOK || !validLocale(in.Locale) {
		return errInvalid
	}
	ctx := r.Context()
	branch, err := s.q.BranchForHost(ctx, requestHost(r))
	if err != nil {
		return err
	}
	settings, err := s.q.SignupSettings(ctx, branch)
	if err != nil {
		return err
	}
	if err := maySignUp(settings, email); err != nil {
		return err
	}
	ip := s.clientIP(r)
	if !s.signupByIP.Allow(ip) {
		return errRateLimited
	}
	s.signupByIP.Add(ip)
	err = s.tx(r, func(q *store.Queries, tx pgx.Tx) error {
		var message river.JobArgs = jobs.PasswordEmailArgs{Email: email}
		if _, err := q.UserByEmail(ctx, email); errors.Is(err, pgx.ErrNoRows) {
			if err := q.SignUp(ctx, store.SignUpParams{BranchID: branch, Email: email, Name: name, Locale: in.Locale}); err != nil {
				return err
			}
			message = jobs.SignupEmailArgs{Email: email}
		} else if err != nil {
			return err
		}
		_, err := s.jobs.InsertTx(ctx, tx, message, nil)
		return err
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// confirmSignup gives an account to someone who has opened the link in the email, or puts them
// on the list of those who wait for approval.
func (s *server) confirmSignup(r *http.Request, token []byte, password string, branch int64) (waiting bool, err error) {
	ctx := r.Context()
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		row, err := q.LockSignupByToken(ctx, token)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && (!row.SignupOpen || row.Signup.BranchID != branch) {
			return errBadLink
		}
		if err != nil {
			return err
		}
		hash, err := auth.HashPassword(ctx, password)
		if err != nil {
			return err
		}
		if waiting = row.SignupApproval; waiting {
			if err := q.ConfirmSignup(ctx, store.ConfirmSignupParams{ID: row.Signup.ID, PasswordHash: &hash}); err != nil {
				return err
			}
			if row.Signup.ConfirmedAt != nil {
				return nil
			}
			return askForApproval(ctx, q, c, row.Signup.BranchID)
		}
		row.Signup.PasswordHash = &hash
		u, err := addSignup(ctx, q, c, row.Signup)
		if err != nil {
			return err
		}
		if err := q.DeleteSignup(ctx, row.Signup.ID); err != nil {
			return err
		}
		return logEvent(ctx, q, u, "user.signed_up", u.Name, nil)
	})
	return waiting, err
}

// askForApproval tells the administrators that someone is waiting.
func askForApproval(ctx context.Context, q *store.Queries, c *enroll.Changes, branch int64) error {
	admins, err := q.ActiveAdmins(ctx, branch)
	if err != nil {
		return err
	}
	emails := make([]river.InsertManyParams, len(admins))
	for i, id := range admins {
		emails[i].Args = jobs.ApprovalEmailArgs{UserID: id}
	}
	return c.Queue(ctx, emails)
}

func addSignup(ctx context.Context, q *store.Queries, c *enroll.Changes, s store.Signup) (store.User, error) {
	u, err := q.CreateUser(ctx, store.CreateUserParams{BranchID: s.BranchID, Email: s.Email, Name: s.Name, Role: string(auth.Learner), Locale: s.Locale, PasswordHash: s.PasswordHash})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "users_email_key" {
		return u, errEmailTaken
	}
	if err != nil {
		return u, err
	}
	c.UsersCreated([]int64{u.ID})
	return u, nil
}

func (s *server) listSignups(w http.ResponseWriter, r *http.Request, u store.User) error {
	rows, err := s.q.WaitingSignups(r.Context(), store.WaitingSignupsParams{BranchID: u.BranchID, MaxRows: 100})
	if err != nil {
		return err
	}
	type signup struct {
		ID          int64     `json:"id"`
		Name        string    `json:"name"`
		Email       string    `json:"email"`
		ConfirmedAt time.Time `json:"confirmed_at"`
	}
	out := []signup{}
	for _, row := range rows {
		out = append(out, signup(row))
	}
	return reply(w, http.StatusOK, map[string][]signup{"signups": out})
}

func (s *server) approveSignup(w http.ResponseWriter, r *http.Request, actor store.User) error {
	return s.decideSignup(w, r, actor, func(q *store.Queries, c *enroll.Changes, signup store.Signup) error {
		u, err := addSignup(r.Context(), q, c, signup)
		if err != nil {
			return err
		}
		if err := c.Queue(r.Context(), []river.InsertManyParams{{Args: jobs.WelcomeEmailArgs{UserID: u.ID}}}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, actor, "user.approved", u.Name, nil)
	})
}

func (s *server) refuseSignup(w http.ResponseWriter, r *http.Request, actor store.User) error {
	return s.decideSignup(w, r, actor, func(q *store.Queries, _ *enroll.Changes, signup store.Signup) error {
		return logEvent(r.Context(), q, actor, "user.refused", signup.Name, nil)
	})
}

// decideSignup takes someone off the list of those who wait for approval.
func (s *server) decideSignup(w http.ResponseWriter, r *http.Request, actor store.User, work func(*store.Queries, *enroll.Changes, store.Signup) error) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		signup, err := q.TakeSignup(r.Context(), store.TakeSignupParams{ID: id, BranchID: actor.BranchID})
		if err != nil {
			return err
		}
		return work(q, c, signup)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}
