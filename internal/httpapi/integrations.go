package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
)

var scopes = []string{"users.read", "courses.read", "progress.read", "directory.sync"}

// Only the first response contains the actual key. Any administrator of the
// same branch can revoke it, even if its creator has left the organization.
func (s *server) keys(w http.ResponseWriter, r *http.Request, u store.User) error {
	ctx := r.Context()
	switch r.Method {
	case "GET":
		rows, err := s.q.Keys(ctx, u.BranchID)
		if err != nil {
			return err
		}
		type key struct {
			ID        int64     `json:"id"`
			Name      string    `json:"name"`
			Scopes    []string  `json:"scopes"`
			CreatedAt time.Time `json:"created_at"`
			Owner     string    `json:"owner"`
		}
		keys := []key{}
		for _, row := range rows {
			keys = append(keys, key(row))
		}
		return reply(w, 200, map[string]any{"keys": keys})
	case "DELETE":
		id, err := pathID(r, "id")
		if err != nil {
			return err
		}
		err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
			name, err := q.DeleteKey(ctx, store.DeleteKeyParams{ID: id, BranchID: u.BranchID})
			if err != nil {
				return err
			}
			return logEvent(ctx, q, u, "key.revoked", name, nil)
		})
		if err != nil {
			return err
		}
		return noContent(w)
	}
	in, err := decode[struct {
		Name   string
		Scopes []string
	}](r)
	name, ok := cleanName(in.Name)
	if err != nil || !ok || len(in.Scopes) == 0 || len(in.Scopes) > len(scopes) {
		return errInvalid
	}
	for i, v := range in.Scopes {
		if !slices.Contains(scopes, v) || slices.Contains(in.Scopes[:i], v) {
			return errInvalid
		}
	}
	token, hash := auth.NewToken()
	var id int64
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		id, err = q.AddKey(ctx, store.AddKeyParams{Name: name, OwnerID: u.ID, TokenHash: hash, Scopes: in.Scopes})
		if err != nil {
			return err
		}
		return logEvent(ctx, q, u, "key.created", name, details{"scopes": in.Scopes})
	})
	if err != nil {
		return err
	}
	return reply(w, 201, map[string]any{"id": id, "key": token})
}

// A versioned integration endpoint never accepts a session cookie.
func (s *server) bearer(scope string, next handler) handler {
	return func(w http.ResponseWriter, r *http.Request, _ store.User) error {
		scheme, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") || len(key) != 43 {
			return errUnauthorized
		}
		branch, err := s.q.BranchForHost(r.Context(), requestHost(r))
		if err != nil {
			return err
		}
		owner, err := s.q.KeyOwner(r.Context(), store.KeyOwnerParams{TokenHash: auth.HashToken(key), BranchID: branch})
		if errors.Is(err, pgx.ErrNoRows) {
			return errUnauthorized
		}
		if err != nil {
			return err
		}
		if !slices.Contains(owner.Scopes, scope) {
			return errForbidden
		}
		return next(w, r, owner.User)
	}
}
