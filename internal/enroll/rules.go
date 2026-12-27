package enroll

import (
	"context"

	"github.com/1112145/open-lms/internal/db/store"
)

// event is what rules react to: people joined a group, completed a course or path, or, without
// any of them, got an account.
type event struct {
	group, course, path *int64
	users               []int64
}

// UsersCreated applies the rules for new accounts.
func (c *Changes) UsersCreated(users []int64) {
	if len(users) > 0 {
		c.events = append(c.events, event{users: users})
	}
}

// applyRules does what the rules say about an event. This can cause more events, but never
// endlessly, because only those count that change something for somebody.
func (c *Changes) applyRules(ctx context.Context, e event) error {
	rules, err := c.Q.RulesFor(ctx, store.RulesForParams{UserID: e.users[0], OnGroupID: e.group, OnCourseID: e.course, OnPathID: e.path})
	if err != nil {
		return err
	}
	for _, r := range rules {
		var got []int64
		var action string
		switch {
		case r.CourseID != nil:
			action = "rule.course_assigned"
			got, _, err = c.enroll(ctx, *r.CourseID, e.users, nil)
		case r.PathID != nil:
			action = "rule.path_assigned"
			got, _, err = c.enrollInPath(ctx, *r.PathID, e.users, nil)
		default:
			action = "rule.group_joined"
			if _, err = c.Q.LockGroup(ctx, store.LockGroupParams{ID: *r.GroupID, BranchID: r.BranchID}); err == nil {
				got, err = c.JoinGroup(ctx, *r.GroupID, e.users)
			}
		}
		if isNoRows(err) {
			// Somebody has just deleted the path or the group, and the rule with it.
			continue
		}
		if err != nil {
			return err
		}
		if len(got) == 0 {
			continue
		}
		names, err := c.Q.UserNames(ctx, got)
		if err != nil {
			return err
		}
		if err := c.logAutomatic(ctx, r.BranchID, action, r.Name, Affected(len(names), names)); err != nil {
			return err
		}
	}
	return nil
}
