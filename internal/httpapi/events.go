package httpapi

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
)

func (s *server) tx(r *http.Request, work func(q *store.Queries, tx pgx.Tx) error) error {
	return pgx.BeginFunc(r.Context(), s.pool, func(tx pgx.Tx) error { return work(s.q.WithTx(tx), tx) })
}

// change is a transaction in which people may receive or complete courses.
func (s *server) change(r *http.Request, work func(q *store.Queries, c *enroll.Changes) error) error {
	return pgx.BeginFunc(r.Context(), s.pool, func(tx pgx.Tx) error {
		c := enroll.In(tx, s.jobs)
		return work(c.Q, c)
	})
}

type details map[string]any

// logEvent records who did what. It belongs in the same transaction as the change, so that
// neither can be saved without the other.
func logEvent(ctx context.Context, q *store.Queries, actor store.User, action, target string, d details) error {
	if d == nil {
		d = details{}
	}
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return q.LogEvent(ctx, store.LogEventParams{BranchID: actor.BranchID, ActorID: &actor.ID, ActorName: actor.Name,
		Action: action, TargetName: target, Details: b})
}

// affected says how many people a change concerns and names them, or the groups they are in.
// The list ends early, because an import can have thousands of people.
func affected(count int, names []string) details {
	if len(names) > 20 {
		names = append(names[:20:20], "…")
	}
	return details{"count": count, "names": names}
}

// logPerson records a change that concerns one other person.
func (s *server) logPerson(ctx context.Context, q *store.Queries, actor store.User, action, target string, person int64) error {
	p, err := q.UserInBranch(ctx, store.UserInBranchParams{ID: person, BranchID: actor.BranchID})
	if err != nil {
		return err
	}
	return logEvent(ctx, q, actor, action, target, details{"person": p.Name})
}

// userChanges lists the new values of what changed.
func userChanges(before, after store.User) details {
	d := details{}
	if before.Name != after.Name {
		d["before"] = before.Name
	}
	if before.Role != after.Role {
		d["role"] = after.Role
	}
	if (before.DisabledAt == nil) != (after.DisabledAt == nil) {
		d["disabled"] = after.DisabledAt != nil
	}
	return d
}

func (s *server) listEvents(w http.ResponseWriter, r *http.Request, u store.User) error {
	before, err := queryID(r, "before", math.MaxInt64)
	if err != nil {
		return err
	}
	rows, err := s.q.ListEvents(r.Context(), store.ListEventsParams{BranchID: u.BranchID, BeforeID: before, MaxRows: usersPerPage + 1})
	if err != nil {
		return err
	}
	type event struct {
		ID         int64           `json:"id"`
		CreatedAt  time.Time       `json:"created_at"`
		ActorName  string          `json:"actor_name"`
		Action     string          `json:"action"`
		TargetName string          `json:"target_name"`
		Details    json.RawMessage `json:"details"`
	}
	out := struct {
		Events []event `json:"events"`
		Next   *int64  `json:"next"`
	}{Events: []event{}}
	if len(rows) > usersPerPage {
		rows = rows[:usersPerPage]
		out.Next = &rows[usersPerPage-1].ID
	}
	for _, e := range rows {
		out.Events = append(out.Events, event{e.ID, e.CreatedAt, e.ActorName, e.Action, e.TargetName, e.Details})
	}
	return reply(w, http.StatusOK, out)
}
