package httpapi

import (
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/report"
	"github.com/1112145/open-lms/internal/sheet"
)

type reportRow struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email,omitempty"`
	Assigned  int32  `json:"assigned"`
	Completed int32  `json:"completed"`
	Overdue   int32  `json:"overdue"`
}

func replyReport(w http.ResponseWriter, rows []reportRow, perPage int) error {
	out := struct {
		Rows []reportRow `json:"rows"`
		Next *int64      `json:"next"`
	}{Rows: append([]reportRow{}, rows...)}
	if len(rows) > perPage {
		out.Rows = out.Rows[:perPage]
		out.Next = &out.Rows[perPage-1].ID
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) courseReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	after, err := queryID(r, "after", 0)
	if err != nil {
		return err
	}
	rows, err := s.q.CourseReport(r.Context(), store.CourseReportParams{BranchID: u.BranchID, AfterID: after, OwnerID: report.OnlyOwn(u), MaxRows: usersPerPage + 1})
	if err != nil {
		return err
	}
	var out []reportRow
	for _, c := range rows {
		out = append(out, reportRow{ID: c.ID, Name: c.Name, Assigned: c.Assigned, Completed: c.Completed, Overdue: c.Overdue})
	}
	return replyReport(w, out, usersPerPage)
}

func (s *server) pathReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	after, err := queryID(r, "after", 0)
	if err != nil {
		return err
	}
	rows, err := s.q.PathReport(r.Context(), store.PathReportParams{BranchID: u.BranchID, AfterID: after, OwnerID: report.OnlyOwn(u), MaxRows: usersPerPage + 1})
	if err != nil {
		return err
	}
	var out []reportRow
	for _, p := range rows {
		out = append(out, reportRow{ID: p.ID, Name: p.Name, Assigned: p.Assigned, Completed: p.Completed, Overdue: p.Overdue})
	}
	return replyReport(w, out, usersPerPage)
}

func (s *server) peopleReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	after, err := queryID(r, "after", 0)
	if err != nil {
		return err
	}
	rows, err := s.q.PeopleReport(r.Context(), store.PeopleReportParams{BranchID: u.BranchID, AfterID: after, MaxRows: usersPerPage + 1})
	if err != nil {
		return err
	}
	var out []reportRow
	for _, p := range rows {
		out = append(out, reportRow(p))
	}
	return replyReport(w, out, usersPerPage)
}

// groupsPerReport is small because each group can stand for hundreds of people, who are all counted.
const groupsPerReport = 20

func (s *server) groupReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	after, err := queryID(r, "after", 0)
	if err != nil {
		return err
	}
	rows, err := s.q.GroupReport(r.Context(), store.GroupReportParams{BranchID: u.BranchID, AfterID: after, MaxRows: groupsPerReport + 1})
	if err != nil {
		return err
	}
	var out []reportRow
	for _, g := range rows {
		out = append(out, reportRow{ID: g.ID, Name: g.Name, Assigned: g.Assigned, Completed: g.Completed, Overdue: g.Overdue})
	}
	return replyReport(w, out, groupsPerReport)
}

const exportBatch = 5000

// download prepares the answer for a file in the format that was asked for.
func download(w http.ResponseWriter, r *http.Request, name string) (*sheet.Writer, error) {
	format := r.URL.Query().Get("format")
	if format != "csv" && format != "xlsx" {
		return nil, errInvalid
	}
	return newFile(w, name+"-"+time.Now().Format(time.DateOnly)+"."+format, format)
}

// newFile prepares the answer for a file that may take a while to write.
func newFile(w http.ResponseWriter, name, format string) (*sheet.Writer, error) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Type", sheet.ContentType(format))
	return sheet.NewWriter(w, format)
}

func pick(u store.User, en, vi []string) []string {
	if u.Locale == "vi" {
		return vi
	}
	return en
}

// brokenDownload ends the connection after a failure in the middle of a file. The browser then
// reports a failed download, instead of keeping half a file that looks complete.
func brokenDownload(r *http.Request, err error) {
	if r.Context().Err() == nil {
		slog.Error("download failed", "path", r.URL.Path, "error", err)
	}
	panic(http.ErrAbortHandler)
}

// exportReport writes one row for each person and course.
func (s *server) exportReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	p := store.ExportEnrollmentsParams{BranchID: u.BranchID, OwnerID: report.OnlyOwn(u)}
	for name, target := range map[string]**int64{"course": &p.CourseID, "path": &p.PathID, "user": &p.UserID, "group": &p.GroupID} {
		id, err := queryID(r, name, 0)
		if err != nil {
			return err
		}
		if id != 0 {
			*target = &id
		}
	}
	return s.sendReport(w, r, u, "progress", p)
}

func (s *server) sendReport(w http.ResponseWriter, r *http.Request, u store.User, name string, p store.ExportEnrollmentsParams) error {
	write, err := report.Progress(r.Context(), s.reports, s.reader(u), p)
	if err != nil {
		return err
	}
	out, err := download(w, r, name)
	if err != nil {
		return err
	}
	if _, err := write(out); err != nil {
		brokenDownload(r, err)
	}
	return nil
}

func (s *server) reader(u store.User) report.Reader {
	return report.Reader{Locale: u.Locale, Location: s.cfg.Location}
}

// analytics uses the installation's calendar so the last day includes today,
// including on days when the local clock changes.
func (s *server) analytics(w http.ResponseWriter, r *http.Request, u store.User) error {
	ctx := r.Context()
	totals, err := s.q.AnalyticsTotals(ctx, u.BranchID)
	if err != nil {
		return err
	}
	today := time.Now().In(s.cfg.Location)
	start := time.Date(today.Year(), today.Month(), today.Day()-13, 0, 0, 0, 0, today.Location())
	rows, err := s.q.AnalyticsDays(ctx, store.AnalyticsDaysParams{Zone: today.Location().String(), Since: start, BranchID: u.BranchID})
	if err != nil {
		return err
	}
	type point struct {
		Day         string `json:"day"`
		Logins      int32  `json:"logins"`
		Completions int32  `json:"completions"`
	}
	byDate := map[string]point{}
	for _, row := range rows {
		byDate[row.Day] = point(row)
	}
	days := make([]point, 14)
	for i := range days {
		d := start.AddDate(0, 0, i).Format(time.DateOnly)
		days[i] = byDate[d]
		days[i].Day = d
	}
	return reply(w, 200, map[string]any{"assigned": totals.Assigned, "completed": totals.Completed, "overdue": totals.Overdue, "days": days})
}
