package httpapi

import (
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
)

func (s *server) customRoles(w http.ResponseWriter, r *http.Request, u store.User) error {
	ctx := r.Context()
	switch r.Method {
	case "GET":
		rows, err := s.q.CustomRoles(ctx, u.BranchID)
		if err != nil {
			return err
		}
		type role struct {
			ID          int64    `json:"id"`
			Name        string   `json:"name"`
			Permissions []string `json:"permissions"`
		}
		list := []role{}
		for _, row := range rows {
			list = append(list, role(row))
		}
		return reply(w, 200, map[string]any{"roles": list})
	case "DELETE":
		id, err := pathID(r, "id")
		if err != nil {
			return err
		}
		err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
			if err := q.LockBranch(ctx, u.BranchID); err != nil {
				return err
			}
			if err := q.ClearAssignments(ctx, store.ClearAssignmentsParams{ID: &id, BranchID: u.BranchID}); err != nil {
				return err
			}
			name, err := q.RemoveRole(ctx, store.RemoveRoleParams{ID: id, BranchID: u.BranchID})
			if err != nil {
				return err
			}
			return logEvent(ctx, q, u, "role.deleted", name, nil)
		})
		if err != nil {
			return err
		}
		return noContent(w)
	}
	in, err := decode[struct {
		Name        string
		Permissions []string
	}](r)
	name, ok := cleanName(in.Name)
	if err != nil || !ok || len(in.Permissions) == 0 || len(in.Permissions) > 5 {
		return errInvalid
	}
	for i, v := range in.Permissions {
		if !auth.Grantable(auth.Permission(v)) || slices.Contains(in.Permissions[:i], v) {
			return errInvalid
		}
	}
	if (slices.Contains(in.Permissions, "courses.edit_any") || slices.Contains(in.Permissions, "reports.view")) && !slices.Contains(in.Permissions, "courses.edit") {
		in.Permissions = append(in.Permissions, "courses.edit")
	}
	var id int64
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		id, err = q.AddRole(ctx, store.AddRoleParams{BranchID: u.BranchID, Name: name, Permissions: in.Permissions})
		if err == pgx.ErrNoRows {
			return errInvalid
		}
		if err != nil {
			return err
		}
		return logEvent(ctx, q, u, "role.created", name, details{"permissions": in.Permissions})
	})
	if err != nil {
		return err
	}
	return reply(w, 201, map[string]int64{"id": id})
}

func grantRole(r *http.Request, q *store.Queries, u *store.User, role *int64) error {
	ctx := r.Context()
	if err := q.LockBranch(ctx, u.BranchID); err != nil {
		return err
	}
	var n int64
	var err error
	if role == nil {
		n, err = q.ClearRole(ctx, store.ClearRoleParams{ID: u.ID, BranchID: u.BranchID})
	} else {
		n, err = q.AssignRole(ctx, store.AssignRoleParams{BranchID: u.BranchID, RoleID: *role, UserID: u.ID})
	}
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound
	}
	u.CustomRoleID = role
	return nil
}
