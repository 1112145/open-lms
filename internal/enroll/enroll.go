// Package enroll gives people courses and records what they complete. The web server uses it for
// what people do, and the worker for what happens on its own.
package enroll

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/db/store"
)

// Changes makes changes inside one transaction, together with the emails that they cause.
type Changes struct {
	TrackCompletions bool
	Q                *store.Queries
	tx               pgx.Tx
	jobs             *river.Client[pgx.Tx]
	// loc decides when a day ends.
	loc *time.Location

	// What settle has to look at once all changes have been made.
	completed []completion
	inPaths   []int64
	events    []event
}

// completion is a course that some people have just completed.
type completion struct {
	course int64
	users  []int64
}

// Run makes changes in one transaction. It starts again when PostgreSQL had to stop it because
// it and another transaction were waiting for each other.
func Run(ctx context.Context, pool *pgxpool.Pool, jobs *river.Client[pgx.Tx], loc *time.Location, work func(c *Changes) error) error {
	for try := 1; ; try++ {
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			c := &Changes{Q: store.New(tx), tx: tx, jobs: jobs, loc: loc}
			if err := work(c); err != nil {
				return err
			}
			return c.settle(ctx)
		})
		var pgErr *pgconn.PgError
		if try < 3 && errors.As(err, &pgErr) && pgErr.Code == "40P01" {
			continue
		}
		return err
	}
}

// settle does what follows from the changes. It waits until all of them have been made, because
// a path may still be missing some of its courses before that.
func (c *Changes) settle(ctx context.Context) error {
	for len(c.completed)+len(c.inPaths)+len(c.events) > 0 {
		completed := c.completed
		c.completed = nil
		for _, d := range completed {
			if err := c.IssueCertificates(ctx, d.course, d.users); err != nil {
				return err
			}
			c.inPaths = append(c.inPaths, d.users...)
			c.events = append(c.events, event{course: &d.course, users: d.users})
		}
		users := distinct(c.inPaths)
		c.inPaths = nil
		if err := c.completePaths(ctx, users); err != nil {
			return err
		}
		events := c.events
		c.events = nil
		for _, e := range events {
			if err := c.applyRules(ctx, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// AssignmentEmailArgs tells someone that they have a new course.
type AssignmentEmailArgs struct {
	UserID   int64 `json:"user_id"`
	CourseID int64 `json:"course_id"`
}

func (AssignmentEmailArgs) Kind() string { return "assignment_email" }

// Enroll gives the course to people who do not have it, together with the courses that it
// requires, and queues an email to each of them. Without a due date, they have as many days as
// the course allows.
func (c *Changes) Enroll(ctx context.Context, course int64, users []int64, due *time.Time) error {
	_, _, err := c.enroll(ctx, course, users, due)
	return err
}

// enroll also returns the people who did not have the course, and the due date that applies.
func (c *Changes) enroll(ctx context.Context, course int64, users []int64, due *time.Time) ([]int64, *time.Time, error) {
	// Publishing also takes this lock, so the number of lessons cannot change underneath.
	k, err := c.Q.LockCourse(ctx, course)
	if err != nil {
		return nil, nil, err
	}
	if due == nil {
		due = c.after(k.PublishedDueDays)
	}
	rows, err := c.give(ctx, store.EnrollParams{CourseID: course, UserIds: users, DueAt: due})
	if err != nil || len(rows) == 0 {
		return nil, due, err
	}
	added := userIDs(rows)
	if err := c.giveRequired(ctx, k, added); err != nil {
		return nil, nil, err
	}
	return added, due, c.tell(ctx, course, added)
}

// Assign gives the course to people. For those who already have it, it only changes the due date.
func (c *Changes) Assign(ctx context.Context, course int64, users []int64, due *time.Time) error {
	_, due, err := c.enroll(ctx, course, users, due)
	if err != nil {
		return err
	}
	return c.Q.SetDueDate(ctx, store.SetDueDateParams{CourseID: course, UserIds: users, DueAt: due})
}

// Unassign takes the course away. The person may have completed a path with that.
func (c *Changes) Unassign(ctx context.Context, course, user int64) (bool, error) {
	n, err := c.Q.Unenroll(ctx, store.UnenrollParams{UserID: user, CourseID: course})
	c.inPaths = append(c.inPaths, user)
	return n > 0, err
}

// Completed records that people have just completed a course.
func (c *Changes) Completed(course int64, users []int64) {
	if len(users) > 0 {
		c.completed = append(c.completed, completion{course, users})
	}
}

// give enrolls people in a course, which must be locked. It returns those who did not have it.
func (c *Changes) give(ctx context.Context, p store.EnrollParams) ([]store.EnrollRow, error) {
	added, err := c.Q.Enroll(ctx, p)
	var done []int64
	for _, a := range added {
		// Some may have completed the course during an earlier assignment.
		if a.Completed {
			done = append(done, a.UserID)
		}
	}
	c.Completed(p.CourseID, done)
	return added, err
}

// giveRequired gives people everything that they have to complete before this course. They have
// the course already, and its email tells them what comes first.
func (c *Changes) giveRequired(ctx context.Context, course store.LockCourseRow, users []int64) error {
	required, err := c.Q.RequiredCourses(ctx, []int64{course.ID})
	if err != nil {
		return err
	}
	for _, id := range required {
		if _, err := c.giveFor(ctx, course, id, users); err != nil {
			return err
		}
	}
	return nil
}

// giveFor gives people a course because another one requires it.
func (c *Changes) giveFor(ctx context.Context, course store.LockCourseRow, required int64, users []int64) ([]int64, error) {
	k, err := c.Q.LockCourse(ctx, required)
	if err != nil {
		return nil, err
	}
	added, err := c.give(ctx, store.EnrollParams{CourseID: required, UserIds: users, NeededBy: &course.ID, DueAt: c.after(k.PublishedDueDays)})
	if err != nil || len(added) == 0 {
		return nil, err
	}
	d := affected(added)
	d["course"] = course.PublishedTitle
	return userIDs(added), c.logAutomatic(ctx, k.BranchID, "course.required", k.PublishedTitle, d)
}

// Require gives newly published requirements of a course to the people who have the course and
// have not started it.
func (c *Changes) Require(ctx context.Context, course int64, before []int64) error {
	k, err := c.Q.LockCourse(ctx, course)
	if err != nil {
		return err
	}
	added := slices.DeleteFunc(slices.Clone(k.PublishedRequires), func(id int64) bool { return slices.Contains(before, id) })
	if len(added) == 0 {
		return nil
	}
	users, err := c.Q.NotStarted(ctx, course)
	if err != nil || len(users) == 0 {
		return err
	}
	more, err := c.Q.RequiredCourses(ctx, added)
	if err != nil {
		return err
	}
	for _, id := range distinct(append(added, more...)) {
		got, err := c.giveFor(ctx, k, id, users)
		if err != nil {
			return err
		}
		if err := c.tell(ctx, id, got); err != nil {
			return err
		}
	}
	return nil
}

// tell queues the emails about a new course.
func (c *Changes) tell(ctx context.Context, course int64, users []int64) error {
	emails := make([]river.InsertManyParams, len(users))
	for i, id := range users {
		emails[i].Args = AssignmentEmailArgs{UserID: id, CourseID: course}
	}
	return c.Queue(ctx, emails)
}

// Queue adds jobs that run once the changes have been saved.
func (c *Changes) Queue(ctx context.Context, jobs []river.InsertManyParams) error {
	if len(jobs) == 0 {
		return nil
	}
	_, err := c.jobs.InsertManyTx(ctx, c.tx, jobs)
	return err
}

// JoinGroup adds people to a group, which must be locked. Those who were not in it get its
// courses and paths, and are returned.
func (c *Changes) JoinGroup(ctx context.Context, group int64, users []int64) ([]int64, error) {
	joined, err := c.Q.AddGroupMembers(ctx, store.AddGroupMembersParams{GroupID: group, UserIds: users})
	if err != nil || len(joined) == 0 {
		return nil, err
	}
	c.events = append(c.events, event{group: &group, users: joined})
	courses, err := c.Q.ListGroupCourses(ctx, group)
	if err != nil {
		return nil, err
	}
	// A fixed order, so that two requests cannot wait for each other.
	slices.SortFunc(courses, func(a, b store.ListGroupCoursesRow) int { return int(a.ID - b.ID) })
	for _, course := range courses {
		if err := c.Enroll(ctx, course.ID, joined, future(course.DueAt)); err != nil {
			return nil, err
		}
	}
	paths, err := c.Q.ListGroupPaths(ctx, group)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(paths, func(a, b store.ListGroupPathsRow) int { return int(a.ID - b.ID) })
	for _, path := range paths {
		if _, _, err := c.enrollInPath(ctx, path.ID, joined, future(path.DueAt)); err != nil {
			return nil, err
		}
	}
	return joined, nil
}

// future drops a due date that is over. Nobody should be overdue on their first day in a group.
func future(due *time.Time) *time.Time {
	if due != nil && due.Before(time.Now()) {
		return nil
	}
	return due
}

// after returns the due date for people who have this many days, or none without a limit.
func (c *Changes) after(days *int32) *time.Time {
	if days == nil {
		return nil
	}
	due := c.endOfDay(int(*days))
	return &due
}

// endOfDay returns the end of the day that is so many days from now, as a due date.
func (c *Changes) endOfDay(days int) time.Time {
	y, m, d := time.Now().In(c.loc).Date()
	return time.Date(y, m, d+days, 23, 59, 59, 0, c.loc)
}

func userIDs(rows []store.EnrollRow) []int64 {
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.UserID
	}
	return ids
}

func distinct(ids []int64) []int64 {
	slices.Sort(ids)
	return slices.Compact(ids)
}

// Affected says how many people a change concerns and names them, or the groups they are in.
// The list ends early, because an import can have thousands of people.
func Affected(count int, names []string) map[string]any {
	if len(names) > 20 {
		names = append(names[:20:20], "…")
	}
	return map[string]any{"count": count, "names": names}
}

func affected(rows []store.EnrollRow) map[string]any {
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Name
	}
	return Affected(len(rows), names)
}

// logAutomatic records something that nobody did by hand. Such an event has no actor.
func (c *Changes) logAutomatic(ctx context.Context, branch int64, action, target string, details map[string]any) error {
	b, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return c.Q.LogEvent(ctx, store.LogEventParams{BranchID: branch, Action: action, TargetName: target, Details: b})
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
