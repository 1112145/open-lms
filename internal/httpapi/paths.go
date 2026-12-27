package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
)

const maxPathCourses = 100

func (s *server) listPaths(w http.ResponseWriter, r *http.Request, u store.User) error {
	var owner *int64
	if !auth.Role(u.Role).Can(auth.EditAnyCourses) {
		owner = &u.ID
	}
	rows, err := s.q.ListPaths(r.Context(), store.ListPathsParams{BranchID: u.BranchID, OwnerID: owner})
	if err != nil {
		return err
	}
	type item struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		OwnerName string `json:"owner_name"`
		// Courses is how many courses the path has.
		Courses int32 `json:"courses"`
	}
	out := []item{}
	for _, p := range rows {
		out = append(out, item(p))
	}
	return reply(w, http.StatusOK, map[string][]item{"paths": out})
}

func (s *server) createPath(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct{ Name string }](r)
	if err != nil {
		return err
	}
	name, ok := cleanName(in.Name)
	if !ok {
		return errInvalid
	}
	var id int64
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if id, err = q.CreatePath(r.Context(), store.CreatePathParams{BranchID: u.BranchID, OwnerID: u.ID, Name: name}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "path.created", name, nil)
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, map[string]int64{"id": id})
}

// path returns the path in the address if this user may change it. To everyone else it does not
// exist.
func (s *server) path(r *http.Request, u store.User) (store.Path, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return store.Path{}, err
	}
	p, err := s.q.PathInBranch(r.Context(), store.PathInBranchParams{ID: id, BranchID: u.BranchID})
	if err == nil && p.OwnerID != u.ID && !auth.Role(u.Role).Can(auth.EditAnyCourses) {
		return store.Path{}, errNotFound
	}
	return p, err
}

func (s *server) getPath(w http.ResponseWriter, r *http.Request, u store.User) error {
	p, err := s.path(r, u)
	if err != nil {
		return err
	}
	rows, err := s.q.ListPathCourses(r.Context(), p.ID)
	if err != nil {
		return err
	}
	out := struct {
		ID          int64       `json:"id"`
		Name        string      `json:"name"`
		Description string      `json:"description"`
		Ordered     bool        `json:"ordered"`
		DueDays     *int32      `json:"due_days"`
		Courses     []courseRef `json:"courses"`
	}{p.ID, p.Name, p.Description, p.Ordered, p.DueDays, []courseRef{}}
	for _, c := range rows {
		out.Courses = append(out.Courses, courseRef(c))
	}
	return reply(w, http.StatusOK, out)
}

// updatePath also gives new courses to the people who have not completed the path.
func (s *server) updatePath(w http.ResponseWriter, r *http.Request, u store.User) error {
	p, err := s.path(r, u)
	if err != nil {
		return err
	}
	in, err := decode[struct {
		Name, Description *string
		Ordered           *bool
		DueDays           *int32  `json:"due_days"`
		CourseIDs         []int64 `json:"course_ids"`
	}](r)
	if err != nil {
		return err
	}
	if in.Name == nil || in.Description == nil || in.Ordered == nil || in.CourseIDs == nil {
		return errInvalid
	}
	name, ok := cleanName(*in.Name)
	if !ok || utf8.RuneCountInString(*in.Description) > 5000 || strings.Contains(*in.Description, "\x00") || !validDays(in.DueDays) ||
		len(in.CourseIDs) > maxPathCourses || len(unique(in.CourseIDs)) != len(in.CourseIDs) {
		return errInvalid
	}
	ctx := r.Context()
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		if _, err := q.LockPath(ctx, p.ID); err != nil {
			return err
		}
		rows, err := q.ListPathCourses(ctx, p.ID)
		if err != nil {
			return err
		}
		var before []int64
		for _, k := range rows {
			before = append(before, k.ID)
		}
		if err := usable(ctx, q, u, in.CourseIDs, before); err != nil {
			return err
		}
		if err := q.UpdatePath(ctx, store.UpdatePathParams{ID: p.ID, Name: name, Description: strings.TrimSpace(*in.Description),
			Ordered: *in.Ordered, DueDays: in.DueDays}); err != nil {
			return err
		}
		if slices.Equal(before, in.CourseIDs) {
			return nil
		}
		if err := c.SetPathCourses(ctx, p.ID, in.CourseIDs); err != nil {
			return err
		}
		return logEvent(ctx, q, u, "path.changed", name, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// deletePath leaves the courses with the people who got them.
func (s *server) deletePath(w http.ResponseWriter, r *http.Request, u store.User) error {
	p, err := s.path(r, u)
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if err := q.DeletePath(r.Context(), p.ID); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "path.deleted", p.Name, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) listPathLearners(w http.ResponseWriter, r *http.Request, u store.User) error {
	p, err := s.path(r, u)
	if err != nil {
		return err
	}
	after, err := queryID(r, "after", 0)
	if err != nil {
		return err
	}
	rows, err := s.q.ListPathLearners(r.Context(), store.ListPathLearnersParams{PathID: p.ID, AfterID: after, MaxRows: usersPerPage + 1})
	if err != nil {
		return err
	}
	type learner struct {
		person
		// Courses is how many courses of the path the person has.
		Courses     int32      `json:"courses"`
		CoursesDone int32      `json:"courses_done"`
		AssignedAt  time.Time  `json:"assigned_at"`
		DueAt       *time.Time `json:"due_at"`
		CompletedAt *time.Time `json:"completed_at"`
	}
	out := struct {
		Learners []learner `json:"learners"`
		Next     *int64    `json:"next"`
	}{[]learner{}, nil}
	if len(rows) > usersPerPage {
		rows = rows[:usersPerPage]
		out.Next = &rows[usersPerPage-1].ID
	}
	for _, l := range rows {
		out.Learners = append(out.Learners, learner{person{l.ID, l.Name, l.Email}, l.Courses, l.CoursesDone, l.AssignedAt, l.DueAt, l.CompletedAt})
	}
	return reply(w, http.StatusOK, out)
}

// assignPath gives the path to people and groups. For those who already have it, it only changes
// the due date.
func (s *server) assignPath(w http.ResponseWriter, r *http.Request, u store.User) error {
	p, err := s.path(r, u)
	if err != nil {
		return err
	}
	in, err := readAssignment(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		if _, err := q.LockPath(ctx, p.ID); err != nil {
			return err
		}
		courses, err := q.ListPathCourses(ctx, p.ID)
		if err != nil {
			return err
		}
		if len(courses) == 0 {
			return errEmptyPath
		}
		people, names, err := in.people(ctx, q, u.BranchID, func(group int64) error {
			return q.SetGroupPath(ctx, store.SetGroupPathParams{GroupID: group, PathID: p.ID, DueAt: in.DueAt})
		})
		if err != nil {
			return err
		}
		if err := c.AssignPath(ctx, p.ID, people, in.DueAt); err != nil {
			return err
		}
		return logEvent(ctx, q, u, "path.assigned", p.Name, enroll.Affected(len(people), names))
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) unassignPath(w http.ResponseWriter, r *http.Request, u store.User) error {
	p, err := s.path(r, u)
	if err != nil {
		return err
	}
	user, err := pathID(r, "user")
	if err != nil {
		return err
	}
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		had, err := c.UnassignPath(r.Context(), p.ID, user)
		if err != nil {
			return err
		}
		if !had {
			return errNotFound
		}
		return s.logPerson(r.Context(), q, u, "path.unassigned", p.Name, user)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// myPath is a path as the learner sees it.
type myPath struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Ordered     bool       `json:"ordered"`
	DueAt       *time.Time `json:"due_at"`
	CompletedAt *time.Time `json:"completed_at"`
	// CourseIDs are the courses of the path that the learner has, in their order.
	CourseIDs []int64 `json:"course_ids"`
}

func myPaths(rows []store.MyPathsRow) []myPath {
	out := []myPath{}
	for _, p := range rows {
		// Every course may have been taken away again.
		if len(p.CourseIds) > 0 || p.CompletedAt != nil {
			out = append(out, myPath{p.ID, p.Name, p.Description, p.Ordered, p.DueAt, p.CompletedAt, append([]int64{}, p.CourseIds...)})
		}
	}
	return out
}
