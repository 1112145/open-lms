package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
)

const scimSchema = "urn:ietf:params:scim:schemas:core:2.0:User"
const scimMessages = "urn:ietf:params:scim:api:messages:2.0:"

func directoryReply(w http.ResponseWriter, status int, value any) error {
	w.Header().Set("Content-Type", "application/scim+json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(value)
}

func directoryError(w http.ResponseWriter, status int, detail string) error {
	return directoryReply(w, status, map[string]any{"schemas": []string{scimMessages + "Error"}, "status": strconv.Itoa(status), "detail": detail})
}

func resource(u store.User) map[string]any {
	out := map[string]any{"schemas": []string{scimSchema}, "id": strconv.FormatInt(u.ID, 10), "displayName": u.Name,
		"userName": u.Email, "active": u.DisabledAt == nil, "emails": []map[string]any{{"primary": true, "value": u.Email}}}
	if u.ExternalID != nil {
		out["externalId"] = *u.ExternalID
	}
	return out
}

var directoryFilter = regexp.MustCompile(`(?i)^(userName|externalId)\s+eq\s+"([^"]+)"$`)

func (s *server) directoryUsers(w http.ResponseWriter, r *http.Request, u store.User) error {
	index, err := queryID(r, "startIndex", 1)
	size, e := queryID(r, "count", 100)
	if err != nil || e != nil || index < 1 || index > 1<<31 || size < 0 {
		return directoryError(w, 400, "Invalid page")
	}
	p := store.DirectoryUsersParams{BranchID: u.BranchID, SkipRows: int32(index - 1), MaxRows: int32(min(size, 100))}
	if filter := strings.TrimSpace(r.URL.Query().Get("filter")); filter != "" {
		match := directoryFilter.FindStringSubmatch(filter)
		if match == nil || strings.ContainsRune(filter, 0) {
			return directoryError(w, 400, "Use userName eq or externalId eq")
		}
		if strings.EqualFold(match[1], "userName") {
			p.Email = strings.ToLower(match[2])
		} else {
			p.External = match[2]
		}
	}
	ctx := r.Context()
	count, err := s.q.DirectoryCount(ctx, store.DirectoryCountParams{BranchID: u.BranchID, Email: p.Email, External: p.External})
	if err != nil {
		return err
	}
	rows, err := s.q.DirectoryUsers(ctx, p)
	if err != nil {
		return err
	}
	list := []map[string]any{}
	for _, row := range rows {
		list = append(list, resource(store.User{ID: row.ID, Name: row.Name, Email: row.Email, ExternalID: row.ExternalID, DisabledAt: row.DisabledAt}))
	}
	return directoryReply(w, 200, map[string]any{"schemas": []string{scimMessages + "ListResponse"}, "Resources": list, "totalResults": count, "startIndex": index, "itemsPerPage": len(list)})
}

type directoryInput struct {
	UserName, DisplayName string
	Active                *bool
	ExternalID            *string
	Name                  struct{ Formatted, GivenName, FamilyName string }
	Operations            []struct {
		Op, Path string
		Value    json.RawMessage
	}
}

func (d *directoryInput) patch() bool {
	ops := d.Operations
	*d = directoryInput{}
	if len(ops) == 0 {
		return false
	}
	for _, op := range ops {
		if !strings.EqualFold(op.Op, "replace") && !strings.EqualFold(op.Op, "add") {
			return false
		}
		var field any
		switch strings.ToLower(op.Path) {
		case "active":
			field = &d.Active
		case "displayname", "name.formatted":
			field = &d.DisplayName
		case "externalid":
			field = &d.ExternalID
		case "username":
			field = &d.UserName
		case "":
			field = d
		default:
			return false
		}
		if json.Unmarshal(op.Value, field) != nil {
			return false
		}
	}
	return d.Active != nil || d.DisplayName != "" || d.ExternalID != nil || d.UserName != ""
}

// HR can provision learners and disable leavers. It cannot create privileged
// accounts, promote a user, or take over an existing account by changing its email.
func (s *server) directoryUser(w http.ResponseWriter, r *http.Request, actor store.User) error {
	ctx := r.Context()
	creating := r.Method == "POST"
	var id int64
	var err error
	if !creating {
		if id, err = pathID(r, "id"); err != nil {
			return directoryError(w, 404, "Unknown user")
		}
	}
	if r.Method == "GET" {
		u, err := s.q.UserInBranch(ctx, store.UserInBranchParams{ID: id, BranchID: actor.BranchID})
		if errors.Is(err, pgx.ErrNoRows) {
			return directoryError(w, 404, "Unknown user")
		}
		if err != nil {
			return err
		}
		return directoryReply(w, 200, resource(u))
	}
	var in directoryInput
	if r.Method == "DELETE" {
		disabled := false
		in.Active = &disabled
	} else if json.NewDecoder(r.Body).Decode(&in) != nil || (r.Method == "PATCH" && !in.patch()) {
		return directoryError(w, 400, "Unsupported user update")
	}
	if in.ExternalID != nil {
		if _, ok := cleanName(*in.ExternalID); !ok {
			return directoryError(w, 400, "Invalid externalId")
		}
	}
	if in.DisplayName == "" {
		in.DisplayName = in.Name.Formatted
	}
	if in.DisplayName == "" {
		in.DisplayName = strings.TrimSpace(in.Name.GivenName + " " + in.Name.FamilyName)
	}
	var result store.User
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		var old store.User
		var err error
		name, email := in.DisplayName, in.UserName
		external := in.ExternalID
		if !creating {
			if _, err := q.LockActiveAdmins(ctx, actor.BranchID); err != nil {
				return err
			}
			old, err = q.UserInBranch(ctx, store.UserInBranchParams{ID: id, BranchID: actor.BranchID})
			if err != nil {
				return err
			}
			if old.Role != "learner" || old.CustomRoleID != nil {
				return errForbidden
			}
			if name == "" {
				name = old.Name
			}
			if email == "" {
				email = old.Email
			}
			if external == nil {
				external = old.ExternalID
			}
		}
		email, valid := auth.NormalizeEmail(email)
		if !valid || (!creating && email != old.Email) {
			return errInvalid
		}
		if name == "" {
			name = email
		}
		name, valid = cleanName(name)
		if !valid {
			return errInvalid
		}
		if creating {
			old, err = q.CreateUser(ctx, store.CreateUserParams{BranchID: actor.BranchID, Name: name, Email: email, Role: "learner", Locale: actor.Locale})
			if err != nil {
				return err
			}
		}
		disabled := old.DisabledAt != nil
		if in.Active != nil {
			disabled = !*in.Active
		}
		result, err = q.SyncUser(ctx, store.SyncUserParams{ID: old.ID, BranchID: actor.BranchID, Name: name, Email: email, Disabled: disabled, ExternalID: external})
		if err != nil {
			return err
		}
		if disabled {
			if err := errors.Join(q.DeleteUserSessions(ctx, old.ID), q.DeleteUserPasswordTokens(ctx, old.ID)); err != nil {
				return err
			}
		} else if creating {
			c.UsersCreated([]int64{old.ID})
		}
		return logEvent(ctx, q, actor, "directory.synced", result.Name, details{"disabled": disabled})
	})
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return directoryError(w, 404, "Unknown user")
	case errors.Is(err, errForbidden):
		return directoryError(w, 403, "Only learner accounts can be synchronized")
	case errors.Is(err, errInvalid):
		return directoryError(w, 400, "Use a valid, immutable email for userName")
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		return directoryError(w, 409, "User already exists")
	case err != nil:
		return err
	case r.Method == "DELETE":
		return noContent(w)
	case creating:
		w.Header().Set("Location", "/api/scim/v2/Users/"+strconv.FormatInt(result.ID, 10))
		return directoryReply(w, 201, resource(result))
	}
	return directoryReply(w, 200, resource(result))
}
