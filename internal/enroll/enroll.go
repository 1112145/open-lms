// Package enroll gives people courses and records what they complete. The web server uses it for
// what people do, and the worker for what happens on its own.
package enroll

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/db/store"
)

// Changes makes changes inside one transaction, together with the emails that they cause.
type Changes struct {
	Q    *store.Queries
	tx   pgx.Tx
	jobs *river.Client[pgx.Tx]
	// loc decides when a day ends.
	loc *time.Location
}

func In(tx pgx.Tx, jobs *river.Client[pgx.Tx], loc *time.Location) *Changes {
	return &Changes{Q: store.New(tx), tx: tx, jobs: jobs, loc: loc}
}

// AssignmentEmailArgs tells someone that they have a new course.
type AssignmentEmailArgs struct {
	UserID   int64 `json:"user_id"`
	CourseID int64 `json:"course_id"`
}

func (AssignmentEmailArgs) Kind() string { return "assignment_email" }

// Enroll gives the course to people who do not have it and queues an email to each of them.
func (c *Changes) Enroll(ctx context.Context, course int64, users []int64, due *time.Time) error {
	// Publishing also takes this lock, so the number of lessons cannot change underneath.
	if _, err := c.Q.LockCourse(ctx, course); err != nil {
		return err
	}
	added, err := c.Q.Enroll(ctx, store.EnrollParams{UserIds: users, CourseID: course, DueAt: due})
	if err != nil || len(added) == 0 {
		return err
	}
	// Some may have completed the course during an earlier assignment.
	if err := c.IssueCertificates(ctx, course, added); err != nil {
		return err
	}
	return c.tell(ctx, course, added)
}

// tell queues the emails about a new course.
func (c *Changes) tell(ctx context.Context, course int64, users []int64) error {
	emails := make([]river.InsertManyParams, len(users))
	for i, id := range users {
		emails[i].Args = AssignmentEmailArgs{UserID: id, CourseID: course}
	}
	_, err := c.jobs.InsertManyFastTx(ctx, c.tx, emails)
	return err
}

// JoinGroup adds people to a group, which must be locked, and gives them its courses.
func (c *Changes) JoinGroup(ctx context.Context, group int64, users []int64) error {
	if err := c.Q.AddGroupMembers(ctx, store.AddGroupMembersParams{GroupID: group, UserIds: users}); err != nil {
		return err
	}
	courses, err := c.Q.ListGroupCourses(ctx, group)
	if err != nil {
		return err
	}
	// A fixed order, so that two requests cannot wait for each other.
	slices.SortFunc(courses, func(a, b store.ListGroupCoursesRow) int { return int(a.ID - b.ID) })
	for _, course := range courses {
		due := course.DueAt
		if due != nil && due.Before(time.Now()) {
			// Nobody should be overdue on their first day in the group.
			due = nil
		}
		if err := c.Enroll(ctx, course.ID, users, due); err != nil {
			return err
		}
	}
	return nil
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
