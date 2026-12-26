package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/jobs"
)

type person struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type group struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Members int32  `json:"members"`
}

// findPeople suggests people and groups to assign a course to.
func (s *server) findPeople(w http.ResponseWriter, r *http.Request, u store.User) error {
	q := search(r)
	out := struct {
		People []person `json:"people"`
		Groups []group  `json:"groups"`
	}{[]person{}, []group{}}
	if q != "" {
		users, err := s.q.SearchUsers(r.Context(), store.SearchUsersParams{BranchID: u.BranchID, Query: q, MaxRows: 20})
		if err != nil {
			return err
		}
		for _, p := range users {
			if p.DisabledAt == nil {
				out.People = append(out.People, person{p.ID, p.Name, p.Email})
			}
		}
		groups, err := s.q.SearchGroups(r.Context(), store.SearchGroupsParams{BranchID: u.BranchID, Query: q, MaxRows: 20})
		if err != nil {
			return err
		}
		for _, g := range groups {
			out.Groups = append(out.Groups, group(g))
		}
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) listGroups(w http.ResponseWriter, r *http.Request, u store.User) error {
	rows, err := s.q.ListGroups(r.Context(), u.BranchID)
	if err != nil {
		return err
	}
	out := []group{}
	for _, g := range rows {
		out = append(out, group(g))
	}
	return reply(w, http.StatusOK, map[string][]group{"groups": out})
}

func groupError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "groups_branch_id_name_key" {
		return errNameTaken
	}
	return err
}

func (s *server) createGroup(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct{ Name string }](r)
	if err != nil {
		return err
	}
	name, ok := cleanName(in.Name)
	if !ok {
		return errInvalid
	}
	var g store.CreateGroupRow
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if g, err = q.CreateGroup(r.Context(), store.CreateGroupParams{BranchID: u.BranchID, Name: name}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "group.created", name, nil)
	})
	if err != nil {
		return groupError(err)
	}
	return reply(w, http.StatusCreated, group{ID: g.ID, Name: g.Name})
}

func (s *server) group(r *http.Request, u store.User) (store.GroupInBranchRow, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return store.GroupInBranchRow{}, err
	}
	return s.q.GroupInBranch(r.Context(), store.GroupInBranchParams{ID: id, BranchID: u.BranchID})
}

func (s *server) getGroup(w http.ResponseWriter, r *http.Request, u store.User) error {
	g, err := s.group(r, u)
	if err != nil {
		return err
	}
	after, err := queryID(r, "after", 0)
	if err != nil {
		return err
	}
	members, err := s.q.ListGroupMembers(r.Context(), store.ListGroupMembersParams{GroupID: g.ID, AfterID: after, MaxRows: usersPerPage + 1})
	if err != nil {
		return err
	}
	courses, err := s.q.ListGroupCourses(r.Context(), g.ID)
	if err != nil {
		return err
	}
	type groupCourse struct {
		ID    int64      `json:"id"`
		Title string     `json:"title"`
		DueAt *time.Time `json:"due_at"`
	}
	out := struct {
		ID      int64         `json:"id"`
		Name    string        `json:"name"`
		Members []person      `json:"members"`
		Next    *int64        `json:"next"`
		Courses []groupCourse `json:"courses"`
	}{g.ID, g.Name, []person{}, nil, []groupCourse{}}
	if len(members) > usersPerPage {
		members = members[:usersPerPage]
		out.Next = &members[usersPerPage-1].ID
	}
	for _, m := range members {
		out.Members = append(out.Members, person(m))
	}
	for _, c := range courses {
		out.Courses = append(out.Courses, groupCourse(c))
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) renameGroup(w http.ResponseWriter, r *http.Request, u store.User) error {
	g, err := s.group(r, u)
	if err != nil {
		return err
	}
	in, err := decode[struct{ Name string }](r)
	if err != nil {
		return err
	}
	name, ok := cleanName(in.Name)
	if !ok {
		return errInvalid
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if _, err := q.RenameGroup(r.Context(), store.RenameGroupParams{ID: g.ID, BranchID: u.BranchID, Name: name}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "group.renamed", name, details{"before": g.Name})
	})
	if err != nil {
		return groupError(err)
	}
	return noContent(w)
}

// deleteGroup leaves the members' courses and progress as they are.
func (s *server) deleteGroup(w http.ResponseWriter, r *http.Request, u store.User) error {
	g, err := s.group(r, u)
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if _, err := q.DeleteGroup(r.Context(), store.DeleteGroupParams{ID: g.ID, BranchID: u.BranchID}); err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "group.deleted", g.Name, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// activeNames returns the users' names. It fails unless every id is an active user of the branch.
func activeNames(ctx context.Context, q *store.Queries, branch int64, ids []int64) ([]string, error) {
	names, err := q.ActiveUserNames(ctx, store.ActiveUserNamesParams{Ids: ids, BranchID: branch})
	if err == nil && len(names) != len(ids) {
		err = errInvalid
	}
	return names, err
}

// addMembers also gives the new members the group's courses.
func (s *server) addMembers(w http.ResponseWriter, r *http.Request, u store.User) error {
	g, err := s.group(r, u)
	if err != nil {
		return err
	}
	in, err := decode[struct {
		UserIDs []int64 `json:"user_ids"`
	}](r)
	if err != nil {
		return err
	}
	ids := unique(in.UserIDs)
	if len(ids) == 0 {
		return errInvalid
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.LockGroup(ctx, store.LockGroupParams{ID: g.ID, BranchID: u.BranchID}); err != nil {
			return err
		}
		names, err := activeNames(ctx, q, u.BranchID, ids)
		if err != nil {
			return err
		}
		if err := s.joinGroup(ctx, tx, g.ID, ids); err != nil {
			return err
		}
		return logEvent(ctx, q, u, "group.members_added", g.Name, affected(len(ids), names))
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// joinGroup adds people to a group, which must be locked, and gives them its courses.
func (s *server) joinGroup(ctx context.Context, tx pgx.Tx, group int64, users []int64) error {
	q := s.q.WithTx(tx)
	if err := q.AddGroupMembers(ctx, store.AddGroupMembersParams{GroupID: group, UserIds: users}); err != nil {
		return err
	}
	courses, err := q.ListGroupCourses(ctx, group)
	if err != nil {
		return err
	}
	// A fixed order, so that two requests cannot wait for each other.
	slices.SortFunc(courses, func(a, b store.ListGroupCoursesRow) int { return int(a.ID - b.ID) })
	for _, c := range courses {
		due := c.DueAt
		if due != nil && due.Before(time.Now()) {
			// Nobody should be overdue on their first day in the group.
			due = nil
		}
		if err := s.enroll(ctx, tx, c.ID, users, due); err != nil {
			return err
		}
	}
	return nil
}

func (s *server) removeMember(w http.ResponseWriter, r *http.Request, u store.User) error {
	g, err := s.group(r, u)
	if err != nil {
		return err
	}
	user, err := pathID(r, "user")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		n, err := q.RemoveGroupMember(r.Context(), store.RemoveGroupMemberParams{GroupID: g.ID, UserID: user})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		return s.logPerson(r.Context(), q, u, "group.member_removed", g.Name, user)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// removeGroupCourse stops giving the course to people who join later. Members keep it.
func (s *server) removeGroupCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	g, err := s.group(r, u)
	if err != nil {
		return err
	}
	course, err := pathID(r, "course")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		n, err := q.RemoveGroupCourse(r.Context(), store.RemoveGroupCourseParams{GroupID: g.ID, CourseID: course})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		title, err := q.CourseTitle(r.Context(), course)
		if err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "group.course_removed", g.Name, details{"course": title})
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func unique(ids []int64) []int64 {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	return slices.Compact(ids)
}

// enroll gives the course to people who do not have it and queues an email to each of them.
func (s *server) enroll(ctx context.Context, tx pgx.Tx, course int64, users []int64, due *time.Time) error {
	q := s.q.WithTx(tx)
	// Publishing also takes this lock, so the number of lessons cannot change underneath.
	if _, err := q.LockCourse(ctx, course); err != nil {
		return err
	}
	added, err := q.Enroll(ctx, store.EnrollParams{UserIds: users, CourseID: course, DueAt: due})
	if err != nil || len(added) == 0 {
		return err
	}
	emails := make([]river.InsertManyParams, len(added))
	for i, id := range added {
		emails[i].Args = jobs.AssignmentEmailArgs{UserID: id, CourseID: course}
	}
	_, err = s.jobs.InsertManyFastTx(ctx, tx, emails)
	return err
}

// assignCourse gives the course to people and groups. For those who already have it, it only
// changes the due date.
func (s *server) assignCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	in, err := decode[struct {
		UserIDs  []int64    `json:"user_ids"`
		GroupIDs []int64    `json:"group_ids"`
		DueAt    *time.Time `json:"due_at"`
	}](r)
	if err != nil {
		return err
	}
	people, groups := unique(in.UserIDs), unique(in.GroupIDs)
	if len(people)+len(groups) == 0 || (in.DueAt != nil && in.DueAt.Before(time.Now())) {
		return errInvalid
	}
	if c.PublishedAt == nil {
		return errNotPublished
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		names, err := activeNames(ctx, q, u.BranchID, people)
		if err != nil {
			return err
		}
		for i, g := range groups {
			name, err := q.LockGroup(ctx, store.LockGroupParams{ID: g, BranchID: u.BranchID})
			if err != nil {
				return err
			}
			names = slices.Insert(names, i, name)
			if err := q.SetGroupCourse(ctx, store.SetGroupCourseParams{GroupID: g, CourseID: c.ID, DueAt: in.DueAt}); err != nil {
				return err
			}
			members, err := q.GroupMemberIDs(ctx, g)
			if err != nil {
				return err
			}
			people = append(people, members...)
		}
		people = unique(people)
		if err := s.enroll(ctx, tx, c.ID, people, in.DueAt); err != nil {
			return err
		}
		if err := q.SetDueDate(ctx, store.SetDueDateParams{CourseID: c.ID, UserIds: people, DueAt: in.DueAt}); err != nil {
			return err
		}
		return logEvent(ctx, q, u, "course.assigned", c.Title, affected(len(people), names))
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) listLearners(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	after, err := queryID(r, "after", 0)
	if err != nil {
		return err
	}
	rows, err := s.q.ListLearners(r.Context(), store.ListLearnersParams{CourseID: c.ID, AfterID: after, MaxRows: usersPerPage + 1})
	if err != nil {
		return err
	}
	type learner struct {
		person
		LessonsDone int32      `json:"lessons_done"`
		AssignedAt  time.Time  `json:"assigned_at"`
		DueAt       *time.Time `json:"due_at"`
		CompletedAt *time.Time `json:"completed_at"`
	}
	out := struct {
		LessonCount int32     `json:"lesson_count"`
		Learners    []learner `json:"learners"`
		Next        *int64    `json:"next"`
	}{c.PublishedLessonCount, []learner{}, nil}
	if len(rows) > usersPerPage {
		rows = rows[:usersPerPage]
		out.Next = &rows[usersPerPage-1].ID
	}
	for _, l := range rows {
		out.Learners = append(out.Learners, learner{person{l.ID, l.Name, l.Email}, l.LessonsDone, l.AssignedAt, l.DueAt, l.CompletedAt})
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) unassign(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	user, err := pathID(r, "user")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		n, err := q.Unenroll(r.Context(), store.UnenrollParams{UserID: user, CourseID: c.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		return s.logPerson(r.Context(), q, u, "course.unassigned", c.Title, user)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}
