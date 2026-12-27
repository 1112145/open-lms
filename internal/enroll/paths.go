package enroll

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/db/store"
)

// PathEmailArgs tells someone that they have a new path. It replaces the emails about its courses.
type PathEmailArgs struct {
	UserID int64 `json:"user_id"`
	PathID int64 `json:"path_id"`
}

func (PathEmailArgs) Kind() string { return "path_email" }

// AssignPath gives the path to people. For those who already have it, it only changes the due
// date.
func (c *Changes) AssignPath(ctx context.Context, path int64, users []int64, due *time.Time) error {
	added, due, err := c.enrollInPath(ctx, path, users, due)
	if err != nil {
		return err
	}
	had := slices.DeleteFunc(slices.Clone(users), func(id int64) bool { return slices.Contains(added, id) })
	return c.Q.SetPathDueDate(ctx, store.SetPathDueDateParams{PathID: path, UserIds: had, DueAt: due})
}

// enrollInPath gives the path and its courses to people who do not have it, and queues an email
// to each of them. It returns these people, and the due date that applies.
func (c *Changes) enrollInPath(ctx context.Context, path int64, users []int64, due *time.Time) (added []int64, _ *time.Time, err error) {
	days, err := c.Q.LockPath(ctx, path)
	if err != nil {
		return nil, nil, err
	}
	if due == nil {
		due = c.after(days)
	}
	courses, err := c.Q.ListPathCourses(ctx, path)
	if err != nil {
		return nil, nil, err
	}
	ids := make([]int64, len(courses))
	for i, k := range courses {
		ids[i] = k.ID
	}
	// Someone may be completing the last course that is left. This waits until it counts.
	if err := c.Q.LockEnrollmentsOf(ctx, store.LockEnrollmentsOfParams{UserIds: users, CourseIds: ids}); err != nil {
		return nil, nil, err
	}
	added, err = c.Q.EnrollInPath(ctx, store.EnrollInPathParams{PathID: path, UserIds: users, DueAt: due})
	if err != nil || len(added) == 0 {
		return nil, due, err
	}
	if _, err := c.givePathCourses(ctx, path, ids, added); err != nil {
		return nil, nil, err
	}
	emails := make([]river.InsertManyParams, len(added))
	for i, id := range added {
		emails[i].Args = PathEmailArgs{UserID: id, PathID: path}
	}
	return added, due, c.Queue(ctx, emails)
}

// given lists who got which course.
type given struct {
	course int64
	users  []int64
}

// givePathCourses gives courses, and what they require, to people who have the path.
func (c *Changes) givePathCourses(ctx context.Context, path int64, courses, users []int64) ([]given, error) {
	required, err := c.Q.RequiredCourses(ctx, courses)
	if err != nil {
		return nil, err
	}
	var out []given
	// A fixed order, so that two requests cannot wait for each other.
	for _, id := range distinct(append(slices.Clone(courses), required...)) {
		k, err := c.Q.LockCourse(ctx, id)
		if err != nil {
			return nil, err
		}
		added, err := c.give(ctx, store.EnrollParams{CourseID: id, UserIds: users, PathID: &path, DueAt: c.after(k.PublishedDueDays)})
		if err != nil {
			return nil, err
		}
		out = append(out, given{id, userIDs(added)})
	}
	c.inPaths = append(c.inPaths, users...)
	return out, nil
}

// SetPathCourses replaces the courses of a path, which must be locked. People who have not
// completed the path get the new ones and lose the old ones, except those that they have started.
func (c *Changes) SetPathCourses(ctx context.Context, path int64, courses []int64) error {
	before, err := c.Q.ListPathCourses(ctx, path)
	if err != nil {
		return err
	}
	added := slices.Clone(courses)
	for _, b := range before {
		added = slices.DeleteFunc(added, func(id int64) bool { return id == b.ID })
	}
	if err := c.Q.ClearPathCourses(ctx, path); err != nil {
		return err
	}
	if err := c.Q.SetPathCourses(ctx, store.SetPathCoursesParams{PathID: path, CourseIds: courses}); err != nil {
		return err
	}
	users, err := c.Q.LockPathLearners(ctx, path)
	if err != nil || len(users) == 0 {
		return err
	}
	required, err := c.Q.RequiredCourses(ctx, courses)
	if err != nil {
		return err
	}
	if err := c.takePathCourses(ctx, path, users, append(slices.Clone(courses), required...)); err != nil {
		return err
	}
	got, err := c.givePathCourses(ctx, path, added, users)
	if err != nil {
		return err
	}
	for _, g := range got {
		if err := c.tell(ctx, g.course, g.users); err != nil {
			return err
		}
	}
	return nil
}

// takePathCourses takes away what people got through the path, except the courses to keep.
func (c *Changes) takePathCourses(ctx context.Context, path int64, users, keep []int64) error {
	// The list must not be nil, because the queries then find nothing.
	keep = append([]int64{}, keep...)
	if err := c.Q.HandOverCourses(ctx, store.HandOverCoursesParams{PathID: path, UserIds: users, Keep: keep}); err != nil {
		return err
	}
	return c.Q.RemovePathCourses(ctx, store.RemovePathCoursesParams{PathID: path, UserIds: users, Keep: keep})
}

// UnassignPath takes the path away, with the courses that the person got through it and has not
// started.
func (c *Changes) UnassignPath(ctx context.Context, path, user int64) (bool, error) {
	n, err := c.Q.LeavePath(ctx, store.LeavePathParams{PathID: path, UserID: user})
	if err != nil || n == 0 {
		return false, err
	}
	return true, c.takePathCourses(ctx, path, []int64{user}, nil)
}

// completePaths completes the paths in which nothing is left to do for these people.
func (c *Changes) completePaths(ctx context.Context, users []int64) error {
	if len(users) == 0 {
		return nil
	}
	if err := c.Q.LockOpenPaths(ctx, users); err != nil {
		return err
	}
	rows, err := c.Q.CompletePaths(ctx, users)
	if err != nil {
		return err
	}
	done := map[int64][]int64{}
	for _, r := range rows {
		done[r.PathID] = append(done[r.PathID], r.UserID)
	}
	for _, path := range slices.Sorted(maps.Keys(done)) {
		c.events = append(c.events, event{path: &path, users: done[path]})
	}
	return nil
}

// Course names a course in a message to a learner.
type Course struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// First returns what someone has to complete before starting this course.
func First(ctx context.Context, q *store.Queries, user, course int64) ([]Course, error) {
	courses, err := q.MyCourses(ctx, user)
	if err != nil {
		return nil, err
	}
	paths, err := q.MyPaths(ctx, user)
	if err != nil {
		return nil, err
	}
	return Waiting(courses, paths)[course], nil
}

// Waiting finds the courses that someone cannot start yet, and what has to be completed before
// each of them. Only courses that the person has can hold up others, so that nobody waits for a
// course that was taken away from them. Whatever has been started stays open.
func Waiting(courses []store.MyCoursesRow, paths []store.MyPathsRow) map[int64][]Course {
	open := map[int64]store.MyCoursesRow{}
	for _, c := range courses {
		if c.CompletedAt == nil {
			open[c.ID] = c
		}
	}
	// What comes first in the paths of each course. The path with the shortest wait counts.
	before := map[int64][]int64{}
	for _, p := range paths {
		if p.CompletedAt != nil {
			continue
		}
		var line []int64
		seen := map[int64]bool{}
		// A course comes after those that it requires, even if the path lists it earlier.
		// Otherwise the two could wait for each other.
		var add func(id int64)
		add = func(id int64) {
			if c, ok := open[id]; ok && !seen[id] {
				seen[id] = true
				for _, r := range c.Requires {
					add(r)
				}
				line = append(line, id)
			}
		}
		for _, id := range p.CourseIds {
			add(id)
		}
		for i, id := range line {
			if !slices.Contains(p.CourseIds, id) {
				continue
			}
			first := line[:i]
			if !p.Ordered {
				first = nil
			}
			if b, ok := before[id]; !ok || len(first) < len(b) {
				before[id] = first
			}
		}
	}
	out := map[int64][]Course{}
	for id, c := range open {
		if c.Started {
			continue
		}
		var waits []int64
		if c.PathID != nil {
			waits = slices.Clone(before[id])
		}
		for _, r := range c.Requires {
			if _, ok := open[r]; ok && !slices.Contains(waits, r) {
				waits = append(waits, r)
			}
		}
		for _, w := range waits {
			out[id] = append(out[id], Course{w, open[w].Title})
		}
	}
	return out
}
