package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
)

// typedRef is something of the given type, such as a group, a course or a path.
type typedRef struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type rule struct {
	ID int64 `json:"id"`
	// On is the group that someone joins, or the course or path that they complete. The type
	// "account" stands for someone who gets an account.
	On typedRef `json:"on"`
	// Give is what they get then.
	Give typedRef `json:"give"`
}

func toRule(r store.ListRulesRow) rule {
	return rule{r.ID, typedRef{r.OnType, r.OnID, r.OnName}, typedRef{r.GiveType, r.GiveID, r.GiveName}}
}

func (s *server) listRules(w http.ResponseWriter, r *http.Request, u store.User) error {
	rows, err := s.q.ListRules(r.Context(), store.ListRulesParams{BranchID: u.BranchID})
	if err != nil {
		return err
	}
	out := []rule{}
	for _, row := range rows {
		out = append(out, toRule(row))
	}
	return reply(w, http.StatusOK, map[string][]rule{"rules": out})
}

// find returns the ID as that of a group, a course or a path, if it exists.
func (e typedRef) find(ctx context.Context, q *store.Queries, u store.User) (group, course, path *int64, err error) {
	switch e.Type {
	case "group":
		_, err = q.GroupInBranch(ctx, store.GroupInBranchParams{ID: e.ID, BranchID: u.BranchID})
		return &e.ID, nil, nil, err
	case "course":
		return nil, &e.ID, nil, usable(ctx, q, u, []int64{e.ID}, nil)
	case "path":
		_, err = q.PathInBranch(ctx, store.PathInBranchParams{ID: e.ID, BranchID: u.BranchID})
		return nil, nil, &e.ID, err
	}
	return nil, nil, nil, errInvalid
}

// createRule adds a rule, which applies from now on. To change a rule, delete it and add another.
func (s *server) createRule(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct{ On, Give typedRef }](r)
	if err != nil {
		return err
	}
	if in.On.Type == in.Give.Type && in.On.ID == in.Give.ID {
		return errInvalid
	}
	ctx := r.Context()
	var out rule
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		p := store.CreateRuleParams{BranchID: u.BranchID}
		if in.On.Type != "account" {
			if p.OnGroupID, p.OnCourseID, p.OnPathID, err = in.On.find(ctx, q, u); err != nil {
				return err
			}
		}
		if p.GroupID, p.CourseID, p.PathID, err = in.Give.find(ctx, q, u); err != nil {
			return err
		}
		id, err := q.CreateRule(ctx, p)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRuleExists
		}
		if err != nil {
			return err
		}
		out, err = logRule(ctx, q, u, "rule.created", id)
		return err
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, out)
}

func (s *server) deleteRule(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if _, err := logRule(r.Context(), q, u, "rule.deleted", id); err != nil {
			return err
		}
		return q.DeleteRule(r.Context(), id)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// logRule records a change to a rule and returns the rule.
func logRule(ctx context.Context, q *store.Queries, u store.User, action string, id int64) (rule, error) {
	rows, err := q.ListRules(ctx, store.ListRulesParams{BranchID: u.BranchID, ID: &id})
	if err != nil {
		return rule{}, err
	}
	if len(rows) == 0 {
		return rule{}, errNotFound
	}
	out := toRule(rows[0])
	return out, logEvent(ctx, q, u, action, "", details{"rule": out})
}
