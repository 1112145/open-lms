package enroll

import (
	"context"
	"encoding/json"
	"time"

	"github.com/1112145/open-lms/internal/db/store"
)

// lateRenewal is how many days people have when their certificate has already expired.
const lateRenewal = 30

// IssueCertificates gives a certificate to those of these people who have completed the course,
// if it has one.
func (c *Changes) IssueCertificates(ctx context.Context, course int64, users []int64) error {
	return c.Q.IssueCertificates(ctx, store.IssueCertificatesParams{CourseID: course, UserIds: users, Zone: c.loc.String()})
}

// Renew assigns the course again to people whose certificate expires soon. They start from the
// beginning, and keep the certificate that they have.
func (c *Changes) Renew(ctx context.Context, course int64) error {
	k, err := c.Q.LockCourse(ctx, course)
	if err != nil {
		return err
	}
	people, err := c.Q.RenewEnrollments(ctx, store.RenewEnrollmentsParams{CourseID: course, LateDueAt: c.endOfDay(lateRenewal)})
	if err != nil || len(people) == 0 {
		return err
	}
	var ids []int64
	var names []string
	for _, p := range people {
		ids = append(ids, p.UserID)
		names = append(names, p.Name)
	}
	if err := c.logAutomatic(ctx, k.BranchID, "course.renewed", k.PublishedTitle, Affected(len(names), names)); err != nil {
		return err
	}
	return c.tell(ctx, course, ids)
}

// endOfDay returns the end of the day that is so many days from now, as a due date.
func (c *Changes) endOfDay(days int) time.Time {
	y, m, d := time.Now().In(c.loc).Date()
	return time.Date(y, m, d+days, 23, 59, 59, 0, c.loc)
}

// Affected says how many people a change concerns and names them, or the groups they are in.
// The list ends early, because an import can have thousands of people.
func Affected(count int, names []string) map[string]any {
	if len(names) > 20 {
		names = append(names[:20:20], "…")
	}
	return map[string]any{"count": count, "names": names}
}

// logAutomatic records something that nobody did by hand. Such an event has no actor.
func (c *Changes) logAutomatic(ctx context.Context, branch int64, action, target string, details map[string]any) error {
	b, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return c.Q.LogEvent(ctx, store.LogEventParams{BranchID: branch, Action: action, TargetName: target, Details: b})
}
