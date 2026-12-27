package jobs

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
)

// RemindFrom is the hour of the day from which reminders are sent.
const RemindFrom = 8

// RemindArgs looks for due dates, and for work to grade, that people should hear about today.
type RemindArgs struct{}

func (RemindArgs) Kind() string { return "remind" }

type remindWorker struct {
	river.WorkerDefaults[RemindArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	jobs *Client
}

func (w *remindWorker) Work(ctx context.Context, _ *river.Job[RemindArgs]) error {
	now := time.Now().In(w.cfg.Location)
	if now.Hour() < RemindFrom {
		return nil
	}
	return w.remind(ctx, now)
}

func (w *remindWorker) remind(ctx context.Context, now time.Time) error {
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		due, err := q.TakeReminders(ctx, store.TakeRemindersParams{Now: now, Zone: w.cfg.Location.String()})
		if err != nil {
			return err
		}
		graders, err := q.TakeGraders(ctx, store.TakeGradersParams{Now: now, Zone: w.cfg.Location.String()})
		if err != nil {
			return err
		}
		// One email for each person, however many courses it is about.
		var learners, managers []int64
		for _, d := range due {
			learners = append(learners, d.UserID)
			if d.Overdue && d.ManagerID != nil {
				managers = append(managers, *d.ManagerID)
			}
		}
		var emails []river.InsertManyParams
		for _, id := range distinct(learners) {
			emails = append(emails, river.InsertManyParams{Args: ReminderEmailArgs{UserID: id}})
		}
		for _, id := range distinct(managers) {
			emails = append(emails, river.InsertManyParams{Args: OverdueEmailArgs{ManagerID: id}})
		}
		for _, id := range graders {
			emails = append(emails, river.InsertManyParams{Args: GradingEmailArgs{UserID: id}})
		}
		if len(emails) == 0 {
			return nil
		}
		_, err = w.jobs.InsertManyTx(ctx, tx, emails)
		return err
	})
}

func distinct(ids []int64) []int64 {
	slices.Sort(ids)
	return slices.Compact(ids)
}

// oneWaiting skips a job while the same one is still waiting, so that emails do not pile up
// while the mail server is down.
var oneWaiting = river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable,
	rivertype.JobStateRunning, rivertype.JobStateScheduled,
}}}

// ReminderEmailArgs tells a learner about courses that are due soon or overdue.
type ReminderEmailArgs struct {
	UserID int64 `json:"user_id"`
}

func (ReminderEmailArgs) Kind() string                 { return "reminder_email" }
func (ReminderEmailArgs) InsertOpts() river.InsertOpts { return oneWaiting }

type reminderEmailWorker struct {
	river.WorkerDefaults[ReminderEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *reminderEmailWorker) Work(ctx context.Context, job *river.Job[ReminderEmailArgs]) error {
	q := store.New(w.pool)
	to, err := q.Contact(ctx, job.Args.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Everything that the learner has been reminded of so far, and at least today's courses.
	days := 1
	for _, d := range to.ReminderDays {
		days = max(days, int(d)+1)
	}
	now := time.Now()
	courses, err := q.DueCourses(ctx, store.DueCoursesParams{UserID: to.ID, Before: now.AddDate(0, 0, days)})
	if err != nil || len(courses) == 0 {
		// Completed in the meantime.
		return err
	}
	return w.send(ctx, reminderEmail(to, courses, w.cfg.SiteURL(to.Domain), now, w.cfg.Location))
}

// OverdueEmailArgs tells a manager what is overdue in the team.
type OverdueEmailArgs struct {
	ManagerID int64 `json:"manager_id"`
}

func (OverdueEmailArgs) Kind() string                 { return "overdue_email" }
func (OverdueEmailArgs) InsertOpts() river.InsertOpts { return oneWaiting }

type overdueEmailWorker struct {
	river.WorkerDefaults[OverdueEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *overdueEmailWorker) Work(ctx context.Context, job *river.Job[OverdueEmailArgs]) error {
	q := store.New(w.pool)
	to, err := q.Contact(ctx, job.Args.ManagerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	courses, err := q.OverdueInTeam(ctx, to.ID)
	if err != nil || len(courses) == 0 {
		return err
	}
	return w.send(ctx, overdueEmail(to, courses, w.cfg.SiteURL(to.Domain), w.cfg.Location))
}
