package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/jobs"
)

const sessionLife = 14 * 24 * time.Hour

func (s *server) cookie(value string, maxAge int) *http.Cookie {
	secure := s.cfg.SecureCookies()
	name := "session"
	if secure {
		// Browsers accept this prefix only from the exact host, over HTTPS.
		name = "__Host-session"
	}
	return &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode}
}

func (s *server) currentUser(r *http.Request) (store.User, error) {
	if v, ok := visitorOf(r.Context()); ok {
		return v.User, nil
	}
	c, err := r.Cookie(s.cookie("", 0).Name)
	if err != nil {
		return store.User{}, errUnauthorized
	}
	row, err := s.q.UserBySession(r.Context(), store.UserBySessionParams{TokenHash: auth.HashToken(c.Value), Host: requestHost(r)})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.User{}, errUnauthorized
	}
	return row.User, err
}

func (s *server) login(w http.ResponseWriter, r *http.Request, _ store.User) error {
	in, err := decode[struct{ Email, Password string }](r)
	if err != nil {
		return err
	}
	email, ok := auth.NormalizeEmail(in.Email)
	if !ok {
		return errBadLogin
	}
	ip := s.clientIP(r)
	account := ip + " " + email
	if !s.loginByAccount.Allow(account) || !s.loginByIP.Allow(ip) {
		return errRateLimited
	}
	branch, err := s.q.BranchForHost(r.Context(), requestHost(r))
	if err != nil {
		return err
	}
	u, err := s.q.UserByEmail(r.Context(), email)
	password, waiting := u.PasswordHash, false
	if errors.Is(err, pgx.ErrNoRows) {
		password, err = s.q.WaitingPassword(r.Context(), store.WaitingPasswordParams{Email: email, BranchID: branch})
		waiting = err == nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	match, err := auth.CheckPassword(r.Context(), password, in.Password)
	if err != nil {
		return err
	}
	if match && waiting {
		return errSignupWaiting
	}
	if !match || u.DisabledAt != nil || u.BranchID != branch {
		s.loginByAccount.Add(account)
		s.loginByIP.Add(ip)
		return errBadLogin
	}
	if err := s.startSession(w, r, u); err != nil {
		return err
	}
	return s.me(w, r, u)
}

func (s *server) startSession(w http.ResponseWriter, r *http.Request, u store.User) error {
	token, hash := auth.NewToken()
	err := s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if err := q.CreateSession(r.Context(), store.CreateSessionParams{
			TokenHash: hash, UserID: u.ID, ExpiresAt: time.Now().Add(sessionLife),
		}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "user.signed_in", u.Name, nil)
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(token, int(sessionLife.Seconds())))
	return nil
}

func (s *server) logout(w http.ResponseWriter, r *http.Request, _ store.User) error {
	if c, err := r.Cookie(s.cookie("", 0).Name); err == nil {
		if err := s.q.DeleteSession(r.Context(), auth.HashToken(c.Value)); err != nil {
			return err
		}
	}
	http.SetCookie(w, s.cookie("", -1))
	return noContent(w)
}

// forgotPassword answers the same way whether or not the address is known.
func (s *server) forgotPassword(w http.ResponseWriter, r *http.Request, _ store.User) error {
	in, err := decode[struct{ Email string }](r)
	if err != nil {
		return err
	}
	email, ok := auth.NormalizeEmail(in.Email)
	if !ok {
		return errInvalid
	}
	ip := s.clientIP(r)
	if !s.resetByIP.Allow(ip) {
		return errRateLimited
	}
	s.resetByIP.Add(ip)
	if _, err := s.jobs.Insert(r.Context(), jobs.PasswordEmailArgs{Email: email}, nil); err != nil {
		return err
	}
	return noContent(w)
}

// setPassword accepts the links from every kind of email. Someone who has signed up may have to
// wait for approval before the password works.
func (s *server) setPassword(w http.ResponseWriter, r *http.Request, _ store.User) error {
	in, err := decode[struct{ Token, Password string }](r)
	if err != nil {
		return err
	}
	if !auth.ValidPassword(in.Password) {
		return errWeakPassword
	}
	waiting := false
	token := auth.HashToken(in.Token)
	branch, err := s.q.BranchForHost(r.Context(), requestHost(r))
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		id, err := q.UsePasswordToken(r.Context(), store.UsePasswordTokenParams{TokenHash: token, BranchID: branch})
		if err != nil {
			return err
		}
		// Hashed only after the link is known to be good, because hashing is expensive.
		hash, err := auth.HashPassword(r.Context(), in.Password)
		if err != nil {
			return err
		}
		return errors.Join(
			q.SetPassword(r.Context(), store.SetPasswordParams{ID: id, PasswordHash: &hash}),
			q.DeleteUserPasswordTokens(r.Context(), id),
			q.DeleteUserSessions(r.Context(), id),
		)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		waiting, err = s.confirmSignup(r, token, in.Password, branch)
	}
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]bool{"waiting": waiting})
}

func (s *server) me(w http.ResponseWriter, r *http.Request, u store.User) error {
	more, err := s.q.Me(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, struct {
		ID          int64             `json:"id"`
		Email       string            `json:"email"`
		Name        string            `json:"name"`
		Role        string            `json:"role"`
		Locale      string            `json:"locale"`
		Permissions []auth.Permission `json:"permissions"`
		// HasTeam is true when others report to this user.
		HasTeam         bool `json:"has_team"`
		HasCertificates bool `json:"has_certificates"`
	}{u.ID, u.Email, u.Name, u.Role, u.Locale, auth.Permissions(u), more.HasTeam, more.HasCertificates})
}

func validLocale(l string) bool { return l == "en" || l == "vi" }

func (s *server) setLocale(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct{ Locale string }](r)
	if err != nil {
		return err
	}
	if !validLocale(in.Locale) {
		return errInvalid
	}
	if err := s.q.SetLocale(r.Context(), store.SetLocaleParams{ID: u.ID, Locale: in.Locale}); err != nil {
		return err
	}
	return noContent(w)
}
