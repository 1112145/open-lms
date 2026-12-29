package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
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

type groupItem struct {
	group
	// FirstMembers are the names of up to three people in the group.
	FirstMembers []string `json:"first_members"`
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
		for _, row := range users {
			if p := row.User; p.DisabledAt == nil {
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
	out := []groupItem{}
	for _, g := range rows {
		out = append(out, groupItem{group{g.ID, g.Name, g.Members}, g.FirstMembers})
	}
	return reply(w, http.StatusOK, map[string][]groupItem{"groups": out})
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
	paths, err := s.q.ListGroupPaths(r.Context(), g.ID)
	if err != nil {
		return err
	}
	type groupCourse struct {
		ID    int64      `json:"id"`
		Title string     `json:"title"`
		DueAt *time.Time `json:"due_at"`
	}
	type groupPath struct {
		ID    int64      `json:"id"`
		Name  string     `json:"name"`
		DueAt *time.Time `json:"due_at"`
	}
	out := struct {
		ID      int64         `json:"id"`
		Name    string        `json:"name"`
		Members []person      `json:"members"`
		Next    *int64        `json:"next"`
		Courses []groupCourse `json:"courses"`
		Paths   []groupPath   `json:"paths"`
	}{g.ID, g.Name, []person{}, nil, []groupCourse{}, []groupPath{}}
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
	for _, p := range paths {
		out.Paths = append(out.Paths, groupPath(p))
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

// addMembers also gives the new members the group's courses and paths.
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
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		if _, err := q.LockGroup(ctx, store.LockGroupParams{ID: g.ID, BranchID: u.BranchID}); err != nil {
			return err
		}
		names, err := activeNames(ctx, q, u.BranchID, ids)
		if err != nil {
			return err
		}
		if _, err := c.JoinGroup(ctx, g.ID, ids); err != nil {
			return err
		}
		return logEvent(ctx, q, u, "group.members_added", g.Name, enroll.Affected(len(ids), names))
	})
	if err != nil {
		return err
	}
	return noContent(w)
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

// removeGroupPath stops giving the path to people who join later. Members keep it.
func (s *server) removeGroupPath(w http.ResponseWriter, r *http.Request, u store.User) error {
	g, err := s.group(r, u)
	if err != nil {
		return err
	}
	path, err := pathID(r, "path")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		n, err := q.RemoveGroupPath(r.Context(), store.RemoveGroupPathParams{GroupID: g.ID, PathID: path})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		p, err := q.PathInBranch(r.Context(), store.PathInBranchParams{ID: path, BranchID: u.BranchID})
		if err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "group.path_removed", g.Name, details{"path": p.Name})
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

// assignment says who gets a course or a path, and until when they should complete it.
type assignment struct {
	UserIDs  []int64    `json:"user_ids"`
	GroupIDs []int64    `json:"group_ids"`
	DueAt    *time.Time `json:"due_at"`
}

func readAssignment(r *http.Request) (assignment, error) {
	in, err := decode[assignment](r)
	if err == nil && (len(in.UserIDs)+len(in.GroupIDs) == 0 || in.DueAt != nil && in.DueAt.Before(time.Now())) {
		err = errInvalid
	}
	return in, err
}

// people returns everyone who is chosen or in a chosen group, with names for the log. It locks
// the groups and calls give for each of them, so that people who join later are included.
func (a assignment) people(ctx context.Context, q *store.Queries, branch int64, give func(group int64) error) (ids []int64, names []string, err error) {
	ids = unique(a.UserIDs)
	people, err := activeNames(ctx, q, branch, ids)
	if err != nil {
		return nil, nil, err
	}
	for _, g := range unique(a.GroupIDs) {
		name, err := q.LockGroup(ctx, store.LockGroupParams{ID: g, BranchID: branch})
		if err != nil {
			return nil, nil, err
		}
		if err := give(g); err != nil {
			return nil, nil, err
		}
		members, err := q.GroupMemberIDs(ctx, g)
		if err != nil {
			return nil, nil, err
		}
		names = append(names, name)
		ids = append(ids, members...)
	}
	return unique(ids), append(names, people...), nil
}

// assignCourse gives the course to people and groups. For those who already have it, it only
// changes the due date.
func (s *server) assignCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	course, err := s.editable(r, u)
	if err != nil {
		return err
	}
	in, err := readAssignment(r)
	if err != nil {
		return err
	}
	if course.PublishedAt == nil {
		return errNotPublished
	}
	ctx := r.Context()
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		people, names, err := in.people(ctx, q, u.BranchID, func(group int64) error {
			return q.SetGroupCourse(ctx, store.SetGroupCourseParams{GroupID: group, CourseID: course.ID, DueAt: in.DueAt})
		})
		if err != nil {
			return err
		}
		if err := c.Assign(ctx, course.ID, people, in.DueAt); err != nil {
			return err
		}
		return logEvent(ctx, q, u, "course.assigned", course.Title, enroll.Affected(len(people), names))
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
		Certificate string     `json:"certificate"`
		HandedIn    bool       `json:"handed_in"`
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
		out.Learners = append(out.Learners, learner{person{l.ID, l.Name, l.Email}, l.LessonsDone, l.AssignedAt, l.DueAt, l.CompletedAt, l.Certificate, l.HandedIn})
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
	err = s.change(r, func(q *store.Queries, changes *enroll.Changes) error {
		had, err := changes.Unassign(r.Context(), c.ID, user)
		if err != nil {
			return err
		}
		if !had {
			return errNotFound
		}
		return s.logPerson(r.Context(), q, u, "course.unassigned", c.Title, user)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}
