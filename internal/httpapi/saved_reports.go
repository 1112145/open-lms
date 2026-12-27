package httpapi

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/jobs"
	"github.com/1112145/open-lms/internal/report"
)

const (
	// maxReports is for a whole branch. The list has no pages.
	maxReports    = 200
	maxRecipients = 50
)

type savedReport struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Content is "progress" or "certificates".
	Content string `json:"content"`
	// Courses is a course or a path, and People a group or the team of a person. The type "all"
	// stands for everything that the owner may see.
	Courses typedRef `json:"courses"`
	People  typedRef `json:"people"`
	Status  string   `json:"status"`
	Days    *int32   `json:"days"`
	Format  string   `json:"format"`
	Every   string   `json:"every"`
	OnDay   int32    `json:"on_day"`
	NextOn  *string  `json:"next_on"`
	// Recipients are those who can still sign in.
	Recipients []person `json:"recipients"`
	Owner      groupRef `json:"owner"`
	// Stopped means that the owner may have no reports anymore.
	Stopped bool `json:"stopped"`
}

func toSavedReports(ctx context.Context, q *store.Queries, branch int64, rows ...store.SavedReportsRow) ([]savedReport, error) {
	var ids []int64
	for _, row := range rows {
		ids = append(ids, row.Report.RecipientIds...)
	}
	slices.Sort(ids)
	active, err := q.ActivePeople(ctx, store.ActivePeopleParams{BranchID: branch, Ids: append([]int64{}, slices.Compact(ids)...)})
	if err != nil {
		return nil, err
	}
	people := map[int64]person{}
	for _, p := range active {
		people[p.ID] = person(p)
	}
	out := []savedReport{}
	for _, row := range rows {
		r := row.Report
		v := savedReport{ID: r.ID, Name: r.Name, Content: r.Content, Courses: typedRef{Type: "all"}, People: typedRef{Type: "all"},
			Status: r.Status, Days: r.Days, Format: r.Format, Every: r.Every, OnDay: r.OnDay, Recipients: []person{},
			Owner: groupRef{row.User.ID, row.User.Name}, Stopped: !report.Allowed(row.User)}
		switch {
		case r.CourseID != nil:
			v.Courses = typedRef{"course", *r.CourseID, row.Course}
		case r.PathID != nil:
			v.Courses = typedRef{"path", *r.PathID, row.Path}
		}
		switch {
		case r.GroupID != nil:
			v.People = typedRef{"group", *r.GroupID, row.GroupName}
		case r.ManagerID != nil:
			v.People = typedRef{"team", *r.ManagerID, row.Manager}
		}
		if r.NextOn.Valid {
			day := r.NextOn.Time.Format(time.DateOnly)
			v.NextOn = &day
		}
		for _, id := range r.RecipientIds {
			if p, ok := people[id]; ok {
				v.Recipients = append(v.Recipients, p)
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// findReport returns a report by its ID. Administrators may see all of them, and instructors
// their own.
func findReport(ctx context.Context, q *store.Queries, u store.User, id int64) (store.SavedReportsRow, error) {
	rows, err := q.SavedReports(ctx, store.SavedReportsParams{BranchID: u.BranchID, OwnerID: report.OnlyOwn(u), ID: &id})
	if err != nil {
		return store.SavedReportsRow{}, err
	}
	if len(rows) == 0 {
		return store.SavedReportsRow{}, errNotFound
	}
	return rows[0], nil
}

func (s *server) listSavedReports(w http.ResponseWriter, r *http.Request, u store.User) error {
	rows, err := s.q.SavedReports(r.Context(), store.SavedReportsParams{BranchID: u.BranchID, OwnerID: report.OnlyOwn(u)})
	if err != nil {
		return err
	}
	out, err := toSavedReports(r.Context(), s.q, u.BranchID, rows...)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string][]savedReport{"reports": out})
}

type reportInput struct {
	Name, Content   string
	Courses, People typedRef
	Status          string
	Days            *int32
	Format, Every   string
	OnDay           int32   `json:"on_day"`
	RecipientIDs    []int64 `json:"recipient_ids"`
}

func (in reportInput) valid() bool {
	statuses := map[string][]string{"progress": {"", "completed", "open", "overdue"}, "certificates": {"", "valid", "expiring", "expired"}}
	lastDay, known := map[string]int32{"never": 0, "day": 0, "week": 7, "month": 31}[in.Every]
	return slices.Contains(statuses[in.Content], in.Status) && (in.Format == "xlsx" || in.Format == "csv") &&
		known && in.OnDay >= min(lastDay, 1) && in.OnDay <= lastDay && validDays(in.Days) &&
		(in.Status == "completed" || (in.Status == "expiring") == (in.Days != nil)) &&
		len(in.RecipientIDs) <= maxRecipients && (in.Every == "never" || len(in.RecipientIDs) > 0)
}

// params checks what the report is about. It must be something that the owner may see.
func (in reportInput) params(ctx context.Context, q *store.Queries, owner store.User, id int64, now time.Time) (store.UpdateReportParams, error) {
	name, ok := cleanName(in.Name)
	if !ok || !in.valid() {
		return store.UpdateReportParams{}, errInvalid
	}
	p := store.UpdateReportParams{ID: id, Name: name, Content: in.Content, Status: in.Status, Days: in.Days, Format: in.Format,
		Every: in.Every, OnDay: in.OnDay, RecipientIds: append([]int64{}, in.RecipientIDs...)}
	var err error
	switch in.Courses.Type {
	case "all":
	case "course", "path":
		_, p.CourseID, p.PathID, err = in.Courses.find(ctx, q, owner)
	default:
		err = errInvalid
	}
	if err != nil {
		return p, err
	}
	switch in.People.Type {
	case "all":
	case "group":
		p.GroupID, _, _, err = in.People.find(ctx, q, owner)
	case "team":
		p.ManagerID = &in.People.ID
		_, err = q.UserInBranch(ctx, store.UserInBranchParams{ID: in.People.ID, BranchID: owner.BranchID})
	default:
		err = errInvalid
	}
	if err != nil {
		return p, err
	}
	people, err := q.ActivePeople(ctx, store.ActivePeopleParams{BranchID: owner.BranchID, Ids: p.RecipientIds})
	if err != nil {
		return p, err
	}
	if len(people) != len(p.RecipientIds) {
		return p, errNotFound
	}
	if now.Hour() >= jobs.RemindFrom {
		now = now.AddDate(0, 0, 1) // Today's emails have been sent.
	}
	p.NextOn = pgtype.Date{Time: report.Next(in.Every, int(in.OnDay), now), Valid: in.Every != "never"}
	return p, nil
}

func (s *server) createSavedReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.saveReport(w, r, u, http.StatusCreated, "report.created", func(q *store.Queries) (int64, error) {
		n, err := q.CountReports(r.Context(), u.BranchID)
		if err != nil {
			return 0, err
		}
		if n >= maxReports {
			return 0, errManyReports
		}
		return q.CreateReport(r.Context(), store.CreateReportParams{BranchID: u.BranchID, OwnerID: u.ID})
	})
}

func (s *server) updateSavedReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.saveReport(w, r, u, http.StatusOK, "report.changed", func(*store.Queries) (int64, error) { return pathID(r, "id") })
}

func (s *server) saveReport(w http.ResponseWriter, r *http.Request, u store.User, status int, action string, find func(*store.Queries) (int64, error)) error {
	in, err := decode[reportInput](r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var out []savedReport
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		id, err := find(q)
		if err != nil {
			return err
		}
		before, err := findReport(ctx, q, u, id)
		if err != nil {
			return err
		}
		p, err := in.params(ctx, q, before.User, id, time.Now().In(s.cfg.Location))
		if err != nil {
			return err
		}
		if err := q.UpdateReport(ctx, p); err != nil {
			return err
		}
		after, err := findReport(ctx, q, u, id)
		if err != nil {
			return err
		}
		if out, err = toSavedReports(ctx, q, u.BranchID, after); err != nil {
			return err
		}
		return logReport(ctx, q, u, action, out[0])
	})
	if err != nil {
		return err
	}
	return reply(w, status, out[0])
}

// logReport also records who gets the report.
func logReport(ctx context.Context, q *store.Queries, u store.User, action string, r savedReport) error {
	recipients := []string{}
	for _, p := range r.Recipients {
		recipients = append(recipients, p.Name)
	}
	return logEvent(ctx, q, u, action, r.Name, details{"recipients": recipients})
}

func (s *server) deleteSavedReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		row, err := findReport(r.Context(), q, u, id)
		if err != nil {
			return err
		}
		if err := q.DeleteReport(r.Context(), id); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "report.deleted", row.Report.Name, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// downloadSavedReport shows what the recipients get.
func (s *server) downloadSavedReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	row, err := findReport(r.Context(), s.q, u, id)
	if err != nil {
		return err
	}
	if !report.Allowed(row.User) {
		return errReportStopped
	}
	now := time.Now().In(s.cfg.Location)
	write, err := report.Saved(r.Context(), s.reports, s.reader(u), row.Report, row.User, now)
	if err != nil {
		return err
	}
	out, err := newFile(w, report.FileName(row.Report.Name, row.Report.Format, now), row.Report.Format)
	if err != nil {
		return err
	}
	if _, err := write(out); err != nil {
		brokenDownload(r, err)
	}
	return nil
}

// sendSavedReport sends a report right away, besides its schedule.
func (s *server) sendSavedReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = s.tx(r, func(q *store.Queries, tx pgx.Tx) error {
		row, err := findReport(ctx, q, u, id)
		if err != nil {
			return err
		}
		if !report.Allowed(row.User) {
			return errReportStopped
		}
		out, err := toSavedReports(ctx, q, u.BranchID, row)
		if err != nil {
			return err
		}
		if len(out[0].Recipients) == 0 {
			return errInvalid
		}
		if _, err := s.jobs.InsertManyTx(ctx, tx, jobs.ReportEmails(row.Report)); err != nil {
			return err
		}
		return logReport(ctx, q, u, "report.sent", out[0])
	})
	if err != nil {
		return err
	}
	return noContent(w)
}
