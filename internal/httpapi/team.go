package httpapi

import (
	"net/http"
	"time"

	"github.com/1112145/open-lms/internal/db/store"
)

// inTeam fails unless the person reports to this user, directly or through others. To everyone
// else the person does not exist.
func (s *server) inTeam(r *http.Request, u store.User, person int64) error {
	ok, err := s.q.ReportsTo(r.Context(), store.ReportsToParams{UserID: person, ManagerID: u.ID})
	if err == nil && !ok {
		err = errNotFound
	}
	return err
}

// teamReport lists the people who report directly to the user, or to someone in the user's team.
func (s *server) teamReport(w http.ResponseWriter, r *http.Request, u store.User) error {
	of, err := queryID(r, "of", u.ID)
	if err != nil {
		return err
	}
	if of != u.ID {
		if err := s.inTeam(r, u, of); err != nil {
			return err
		}
	}
	after, err := queryID(r, "after", 0)
	if err != nil {
		return err
	}
	rows, err := s.q.TeamReport(r.Context(), store.TeamReportParams{ManagerID: of, AfterID: after, MaxRows: usersPerPage + 1})
	if err != nil {
		return err
	}
	type member struct {
		person
		Disabled bool `json:"disabled"`
		// Reports is how many people report directly to this person.
		Reports   int32 `json:"reports"`
		Assigned  int32 `json:"assigned"`
		Completed int32 `json:"completed"`
		Overdue   int32 `json:"overdue"`
	}
	out := struct {
		Rows []member `json:"rows"`
		Next *int64   `json:"next"`
	}{Rows: []member{}}
	if len(rows) > usersPerPage {
		rows = rows[:usersPerPage]
		out.Next = &rows[usersPerPage-1].ID
	}
	for _, p := range rows {
		out.Rows = append(out.Rows, member{person{p.ID, p.Name, p.Email}, p.Disabled, p.Reports, p.Assigned, p.Completed, p.Overdue})
	}
	return reply(w, http.StatusOK, out)
}

// teamMember shows the courses of one person in the user's team.
func (s *server) teamMember(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := s.inTeam(r, u, id); err != nil {
		return err
	}
	p, err := s.q.UserInBranch(r.Context(), store.UserInBranchParams{ID: id, BranchID: u.BranchID})
	if err != nil {
		return err
	}
	rows, err := s.q.MyCourses(r.Context(), id)
	if err != nil {
		return err
	}
	type course struct {
		ID          int64      `json:"id"`
		Title       string     `json:"title"`
		LessonCount int32      `json:"lesson_count"`
		LessonsDone int32      `json:"lessons_done"`
		DueAt       *time.Time `json:"due_at"`
		CompletedAt *time.Time `json:"completed_at"`
		Certificate string     `json:"certificate"`
		HandedIn    bool       `json:"handed_in"`
	}
	paths, err := s.q.MyPaths(r.Context(), id)
	if err != nil {
		return err
	}
	out := struct {
		person
		Courses []course `json:"courses"`
		Paths   []myPath `json:"paths"`
	}{person{p.ID, p.Name, p.Email}, []course{}, myPaths(paths)}
	for _, c := range rows {
		out.Courses = append(out.Courses, course{c.ID, c.Title, c.LessonCount, c.LessonsDone, c.DueAt, c.CompletedAt, c.Certificate, c.HandedIn})
	}
	return reply(w, http.StatusOK, out)
}

// exportTeam writes the progress of everyone who reports to the user, directly or through others.
func (s *server) exportTeam(w http.ResponseWriter, r *http.Request, u store.User) error {
	ids, err := s.q.TeamIDs(r.Context(), u.ID)
	if err != nil {
		return err
	}
	// The list must not be nil, because the query then returns everyone.
	return s.sendReport(w, r, u, "team", store.ExportEnrollmentsParams{BranchID: u.BranchID, UserIds: append([]int64{}, ids...), MaxRows: exportBatch})
}
