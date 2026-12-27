package httpapi

import (
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/jobs"
)

func (s *server) getReminders(w http.ResponseWriter, r *http.Request, u store.User) error {
	row, err := s.q.Reminders(r.Context(), u.BranchID)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"days": row.ReminderDays, "overdue_every": row.OverdueEvery,
		"from_hour": jobs.RemindFrom, "time_zone": s.cfg.Location.String()})
}

func (s *server) setReminders(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct {
		// Days are the days before a due date on which learners are reminded.
		Days []int32
		// OverdueEvery is 0 to send nothing about overdue courses.
		OverdueEvery *int32 `json:"overdue_every"`
	}](r)
	if err != nil {
		return err
	}
	slices.Sort(in.Days)
	days := slices.Compact(append([]int32{}, in.Days...))
	slices.Reverse(days)
	if in.OverdueEvery == nil || *in.OverdueEvery < 0 || *in.OverdueEvery > 365 ||
		in.Days == nil || len(days) > 10 || slices.ContainsFunc(days, func(d int32) bool { return d < 0 || d > 90 }) {
		return errInvalid
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if err := q.SetReminders(r.Context(), store.SetRemindersParams{ID: u.BranchID, ReminderDays: days, OverdueEvery: *in.OverdueEvery}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "reminders.changed", "", nil)
	})
	if err != nil {
		return err
	}
	return s.getReminders(w, r, u)
}
