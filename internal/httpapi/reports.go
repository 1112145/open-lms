package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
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

// onlyOwn limits instructors to their own courses.
func onlyOwn(u store.User) *int64 {
	if auth.Role(u.Role).Can(auth.ViewReports) {
		return nil
	}
	return &u.ID
}

func (s *server) courseReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	after, err := queryID(r, "after", 0)
	if err != nil {
		return err
	}
	rows, err := s.q.CourseReport(r.Context(), store.CourseReportParams{BranchID: u.BranchID, AfterID: after, OwnerID: onlyOwn(u), MaxRows: usersPerPage + 1})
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
	rows, err := s.q.PathReport(r.Context(), store.PathReportParams{BranchID: u.BranchID, AfterID: after, OwnerID: onlyOwn(u), MaxRows: usersPerPage + 1})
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

// download prepares the answer for a file that may take a while to write.
func download(w http.ResponseWriter, r *http.Request, name string) (*sheet.Writer, error) {
	format := r.URL.Query().Get("format")
	if format != "csv" && format != "xlsx" {
		return nil, errInvalid
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+"-"+time.Now().Format("2006-01-02")+"."+format+`"`)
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
	p := store.ExportEnrollmentsParams{BranchID: u.BranchID, OwnerID: onlyOwn(u), MaxRows: exportBatch}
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
	// Read before writing anything, so that a failing query still gives a proper error.
	rows, err := s.reports.ExportEnrollments(r.Context(), p)
	if err != nil {
		return err
	}
	out, err := download(w, r, name)
	if err != nil {
		return err
	}
	if err := s.writeReport(r, u, out, p, rows); err != nil {
		brokenDownload(r, err)
	}
	return nil
}

func (s *server) writeReport(r *http.Request, u store.User, out *sheet.Writer, p store.ExportEnrollmentsParams, rows []store.ExportEnrollmentsRow) (err error) {
	if err := out.Row(pick(u,
		[]string{"Name", "Email", "Course", "Lessons completed", "Lessons", "Status", "Assigned", "Due", "Completed"},
		[]string{"Họ tên", "Email", "Khóa học", "Bài đã học", "Tổng số bài", "Trạng thái", "Ngày giao", "Hạn", "Ngày hoàn thành"})); err != nil {
		return err
	}
	states := pick(u, []string{"Not started", "In progress", "Completed", "Overdue", "Waiting for a grade"},
		[]string{"Chưa học", "Đang học", "Đã hoàn thành", "Quá hạn", "Chờ chấm bài"})
	day := func(t *time.Time) any {
		if t == nil {
			return ""
		}
		return t.In(s.cfg.Location)
	}
	for {
		for _, e := range rows {
			state := states[1]
			switch {
			case e.CompletedAt != nil:
				state = states[2]
			case e.HandedIn:
				state = states[4]
			case e.DueAt != nil && e.DueAt.Before(time.Now()):
				state = states[3]
			case e.LessonsDone == 0:
				state = states[0]
			}
			if err := out.Row(e.Name, e.Email, e.Course, e.LessonsDone, e.LessonCount, state, day(&e.AssignedAt), day(e.DueAt), day(e.CompletedAt)); err != nil {
				return err
			}
		}
		if len(rows) < exportBatch {
			return out.Close()
		}
		p.AfterUser, p.AfterCourse = rows[len(rows)-1].UserID, rows[len(rows)-1].CourseID
		if rows, err = s.reports.ExportEnrollments(r.Context(), p); err != nil {
			return err
		}
	}
}
