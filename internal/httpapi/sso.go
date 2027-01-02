package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/sso"
)

func (s *server) ssoProvider(r *http.Request) (*sso.Provider, error) {
	for _, p := range s.sso {
		if p.ID == r.PathValue("provider") {
			return p, nil
		}
	}
	return nil, errNotFound
}

// ssoReturnURL is where the provider sends people back to. When the browser is on the domain
// from the settings it has to come back there, because only that address has the cookie.
func (s *server) ssoReturnURL(r *http.Request, p *sso.Provider) (string, error) {
	b, err := s.siteBranding(r)
	if err != nil {
		return "", err
	}
	return s.siteAddress(r, b.Domain) + "/api/auth/sso/" + p.ID + "/callback", nil
}

// siteAddress is the public address of the site that a request came to. It is the domain from the
// settings if the request came there, and otherwise the address of the installation.
func (s *server) siteAddress(r *http.Request, domain string) string {
	if requestHost(r) != domain {
		domain = ""
	}
	return s.cfg.SiteURL(domain)
}

func (s *server) ssoCookie(value string, maxAge int) *http.Cookie {
	c := s.cookie(value, maxAge)
	c.Name = strings.Replace(c.Name, "session", "sso", 1)
	return c
}

// startSSO sends the browser to the provider.
func (s *server) startSSO(w http.ResponseWriter, r *http.Request, _ store.User) error {
	p, err := s.ssoProvider(r)
	if err != nil {
		return err
	}
	locale := r.FormValue("locale")
	if !validLocale(locale) {
		locale = "en"
	}
	// Someone who was about to connect an assistant goes on with that.
	then := ""
	if r.FormValue("then") == "connect" {
		then = "connect"
	}
	back, err := s.ssoReturnURL(r, p)
	if err != nil {
		return ssoFailed(w, r, then, err)
	}
	address, secret, err := p.Start(r.Context(), back, r.FormValue("prompt") == "login")
	if err != nil {
		return ssoFailed(w, r, then, err)
	}
	http.SetCookie(w, s.ssoCookie(p.ID+"."+locale+"."+then+"."+secret, 600))
	http.Redirect(w, r, address, http.StatusSeeOther)
	return nil
}

// finishSSO signs in someone who comes back from the provider.
func (s *server) finishSSO(w http.ResponseWriter, r *http.Request, _ store.User) error {
	p, err := s.ssoProvider(r)
	if err != nil {
		return err
	}
	c, err := r.Cookie(s.ssoCookie("", 0).Name)
	if err != nil {
		return ssoFailed(w, r, "", err)
	}
	http.SetCookie(w, s.ssoCookie("", -1))
	provider, rest, _ := strings.Cut(c.Value, ".")
	locale, rest, _ := strings.Cut(rest, ".")
	then, secret, _ := strings.Cut(rest, ".")
	if provider != p.ID {
		secret = ""
	}
	ip := s.clientIP(r)
	if !s.loginByIP.Allow(ip) {
		return ssoFailed(w, r, then, errRateLimited)
	}
	back, err := s.ssoReturnURL(r, p)
	if err != nil {
		return ssoFailed(w, r, then, err)
	}
	person, err := p.Finish(r.Context(), back, secret, r.URL.Query())
	if err != nil {
		s.loginByIP.Add(ip)
		return ssoFailed(w, r, then, err)
	}
	u, err := s.ssoUser(r, person, locale, p.Open)
	if err == nil {
		err = s.startSession(w, r, u)
	}
	if err != nil {
		return ssoFailed(w, r, then, err)
	}
	next := "/"
	if then == "connect" {
		next = connectPage
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
	return nil
}

// ssoFailed explains the problem on the page where the person signs in.
func ssoFailed(w http.ResponseWriter, r *http.Request, then string, err error) error {
	address := "/login"
	if then == "connect" {
		address = connectPage
	}
	var known apiError
	if errors.As(err, &known) {
		address += "?error=" + known.code
	} else if !errors.Is(err, sso.ErrCancelled) {
		slog.WarnContext(r.Context(), "signing in with a provider failed", "error", err)
		address += "?error=sso_failed"
	}
	http.Redirect(w, r, address, http.StatusSeeOther)
	return nil
}

// ssoUser finds the account of someone who has signed in at a provider. Those without one can
// get it in the same way as with the sign-up form, but do not have to confirm their address. They
// always get it if the provider is open.
func (s *server) ssoUser(r *http.Request, p sso.Person, locale string, open bool) (store.User, error) {
	ctx := r.Context()
	var u store.User
	var waiting bool
	err := s.change(r, func(q *store.Queries, c *enroll.Changes) (err error) {
		branch, err := q.BranchForHost(ctx, requestHost(r))
		if err != nil {
			return err
		}
		u, err = q.UserBySSO(ctx, store.UserBySSOParams{Issuer: &p.Issuer, Subject: &p.Subject})
		if errors.Is(err, pgx.ErrNoRows) && p.Email != "" {
			u, err = q.LinkSSO(ctx, store.LinkSSOParams{BranchID: branch, Issuer: &p.Issuer, Subject: &p.Subject, Email: p.Email})
		}
		if err == nil && u.BranchID != branch {
			return errSSOUnknown
		}
		if err == nil && u.DisabledAt != nil {
			return errAccountDisabled
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if p.Email == "" {
			return errSSOUnverified
		}
		signup := store.Signup{BranchID: branch, Email: p.Email, Locale: locale}
		settings := store.SignupSettingsRow{SignupOpen: true}
		if !open {
			if settings, err = q.SignupSettings(ctx, signup.BranchID); err != nil {
				return err
			}
		}
		if !settings.SignupOpen {
			return errSSOUnknown
		}
		if err := maySignUp(settings, p.Email); err != nil {
			return err
		}
		var named bool
		if signup.Name, named = cleanName(p.Name); !named {
			signup.Name, _, _ = strings.Cut(p.Email, "@")
		}
		if waiting = settings.SignupApproval; waiting {
			added, err := q.AddConfirmedSignup(ctx, store.AddConfirmedSignupParams{BranchID: signup.BranchID, Email: signup.Email, Name: signup.Name, Locale: locale})
			if err != nil || added == 0 {
				return err
			}
			return askForApproval(ctx, q, c, signup.BranchID)
		}
		if _, err = addSignup(ctx, q, c, signup); err != nil {
			return err
		}
		if u, err = q.LinkSSO(ctx, store.LinkSSOParams{BranchID: branch, Issuer: &p.Issuer, Subject: &p.Subject, Email: p.Email}); err != nil {
			return err
		}
		return logEvent(ctx, q, u, "user.signed_up", u.Name, nil)
	})
	if err == nil && waiting {
		err = errSignupWaiting
	}
	return u, err
}
