// Package httpapi serves the JSON API and the frontend.
package httpapi

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/jobs"
)

//go:embed openapi.yaml
var openapi []byte

type server struct {
	cfg  config.Config
	pool *pgxpool.Pool
	q    *store.Queries
	jobs *jobs.Client

	loginByAccount, loginByIP, resetByIP *auth.Limiter
}

// handler gets the signed-in user, or an empty one on public routes.
type handler func(w http.ResponseWriter, r *http.Request, u store.User) error

// access says who may call a route. The zero value is refused at startup, so a new route
// cannot be left open by accident.
type access struct {
	kind       string
	permission auth.Permission
}

var (
	public   = access{kind: "public"}
	signedIn = access{kind: "signed in"}
)

func needs(p auth.Permission) access { return access{kind: "permission", permission: p} }

type route struct {
	method, path string
	access       access
	handle       handler
}

func (s *server) routes() []route {
	return []route{
		{"POST", "/api/auth/login", public, s.login},
		{"POST", "/api/auth/logout", public, s.logout},
		{"POST", "/api/auth/forgot-password", public, s.forgotPassword},
		{"POST", "/api/auth/set-password", public, s.setPassword},
		{"GET", "/api/me", signedIn, s.me},
		{"PUT", "/api/me/locale", signedIn, s.setLocale},
		{"GET", "/api/users", needs(auth.ManageUsers), s.listUsers},
		{"POST", "/api/users", needs(auth.ManageUsers), s.createUser},
		{"PUT", "/api/users/{id}", needs(auth.ManageUsers), s.updateUser},
	}
}

func newServer(cfg config.Config, pool *pgxpool.Pool, client *jobs.Client) *server {
	return &server{
		cfg: cfg, pool: pool, q: store.New(pool), jobs: client,
		loginByAccount: auth.NewLimiter(10, 15*time.Minute),
		loginByIP:      auth.NewLimiter(100, 15*time.Minute),
		resetByIP:      auth.NewLimiter(20, time.Hour),
	}
}

// New returns the complete handler. The frontend may be nil.
func New(cfg config.Config, pool *pgxpool.Pool, client *jobs.Client, frontend fs.FS) (http.Handler, error) {
	s := newServer(cfg, pool, client)
	mux := http.NewServeMux()
	for _, rt := range s.routes() {
		if rt.access.kind == "" {
			return nil, errors.New("no access rule for " + rt.method + " " + rt.path)
		}
		mux.Handle(rt.method+" "+rt.path, s.wrap(rt))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		}
	})
	mux.HandleFunc("GET /api/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(openapi)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, r, errNotFound) })
	csp := "default-src 'self'; frame-ancestors 'none'; base-uri 'self'; object-src 'none'; img-src 'self' data:; style-src 'self' 'unsafe-inline'"
	if frontend != nil {
		site, scripts, err := newSite(frontend)
		if err != nil {
			return nil, err
		}
		mux.Handle("/", site)
		csp += "; script-src 'self'" + scripts
	}
	return logRequests(secureHeaders(csp, s.cfg.SecureCookies(), http.NewCrossOriginProtection().Handler(mux))), nil
}

func (s *server) wrap(rt route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		w.Header().Set("Cache-Control", "no-store")
		var u store.User
		if rt.access != public {
			var err error
			if u, err = s.currentUser(r); err != nil {
				fail(w, r, err)
				return
			}
			if p := rt.access.permission; p != "" && !auth.Role(u.Role).Can(p) {
				fail(w, r, errForbidden)
				return
			}
		}
		if err := rt.handle(w, r, u); err != nil {
			fail(w, r, err)
		}
	})
}

// apiError is an error the client may see. The frontend translates the code.
type apiError struct {
	status int
	code   string
}

func (e apiError) Error() string { return e.code }

var (
	errInvalid      = apiError{http.StatusBadRequest, "invalid_input"}
	errUnauthorized = apiError{http.StatusUnauthorized, "not_signed_in"}
	errForbidden    = apiError{http.StatusForbidden, "forbidden"}
	errNotFound     = apiError{http.StatusNotFound, "not_found"}
	errRateLimited  = apiError{http.StatusTooManyRequests, "too_many_attempts"}
	errBadLogin     = apiError{http.StatusUnauthorized, "wrong_email_or_password"}
	errWeakPassword = apiError{http.StatusBadRequest, "weak_password"}
	errBadLink      = apiError{http.StatusBadRequest, "link_expired"}
	errEmailTaken   = apiError{http.StatusConflict, "email_taken"}
	errLastAdmin    = apiError{http.StatusConflict, "last_admin"}
)

func fail(w http.ResponseWriter, r *http.Request, err error) {
	var e apiError
	switch {
	case errors.As(err, &e):
	case errors.Is(err, pgx.ErrNoRows):
		e = errNotFound
	default:
		if r.Context().Err() == nil {
			slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		}
		e = apiError{http.StatusInternalServerError, "server_error"}
	}
	_ = reply(w, e.status, map[string]string{"error": e.code})
}

func reply(w http.ResponseWriter, status int, body any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(body)
}

func noContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func decode[T any](r *http.Request) (T, error) {
	var v T
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		return v, errInvalid
	}
	return v, nil
}

func (s *server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		// The last address is the one our own proxy added.
		all := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if ip := strings.TrimSpace(all[len(all)-1]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func secureHeaders(csp string, https bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		if https {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{w, http.StatusOK}
		next.ServeHTTP(rec, r)
		if !strings.HasPrefix(r.URL.Path, "/_app/") && r.URL.Path != "/healthz" && r.URL.Path != "/readyz" {
			slog.InfoContext(r.Context(), "request", "method", r.Method, "path", r.URL.Path,
				"status", rec.status, "duration", time.Since(start))
		}
	})
}
