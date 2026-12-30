// Package jobs holds the work done in the background by `open-lms worker`.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/files"
)

type Client = river.Client[pgx.Tx]

// NewClient returns a client that can only add jobs.
func NewClient(pool *pgxpool.Pool) (*Client, error) {
	return river.NewClient(riverpgxv5.New(pool), &river.Config{})
}

// NewWorker returns a client that also runs jobs once started.
func NewWorker(pool *pgxpool.Pool, cfg config.Config, storage files.Storage, send SendFunc) (*Client, error) {
	// Jobs add further jobs with a client of their own.
	client, err := NewClient(pool)
	if err != nil {
		return nil, err
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, &statementWorker{pool: pool, cfg: cfg})
	river.AddWorker(workers, &passwordEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &signupEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &approvalEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &welcomeEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &assignmentEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &pathEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &announcementEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &gradedEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &gradingEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &remindWorker{pool: pool, cfg: cfg, jobs: client})
	river.AddWorker(workers, &reminderEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &overdueEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &renewWorker{pool: pool, cfg: cfg, jobs: client})
	river.AddWorker(workers, &reportsWorker{pool: pool, cfg: cfg, jobs: client})
	river.AddWorker(workers, &reportEmailWorker{pool: pool, cfg: cfg, send: send})
	river.AddWorker(workers, &viewsWorker{pool: pool, cfg: cfg, jobs: client})
	river.AddWorker(workers, &viewWorker{pool: pool, cfg: cfg, storage: storage})
	river.AddWorker(workers, &cleanupWorker{pool: pool, cfg: cfg, jobs: client, storage: storage})
	return river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:  slog.Default(),
		Workers: workers,
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 10}, reportQueue: {MaxWorkers: 2},
			// The converters work on one file at a time.
			documentQueue: {MaxWorkers: 1}, videoQueue: {MaxWorkers: 1},
		},
		// Videos take hours. One that is interrupted when the program stops begins again later.
		SoftStopTimeout: 15 * time.Second,
		PeriodicJobs: []*river.PeriodicJob{
			hourly(CleanupArgs{}), hourly(RemindArgs{}), hourly(RenewArgs{}), hourly(ReportsArgs{}), hourly(ViewsArgs{}),
		},
	})
}

func hourly(args river.JobArgs) *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return args, nil }, &river.PeriodicJobOpts{RunOnStart: true})
}

// PasswordEmailArgs asks for an email with a link to choose a password. The address may be
// unknown: the web server adds the job either way, so that its response reveals nothing.
type PasswordEmailArgs struct {
	Email  string `json:"email"`
	Invite bool   `json:"invite"`
}

func (PasswordEmailArgs) Kind() string { return "password_email" }

// InsertOpts sends at most one email per address every five minutes.
func (PasswordEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: 5 * time.Minute}}
}

const (
	ResetLinkLife  = time.Hour
	InviteLinkLife = 7 * 24 * time.Hour
)

type passwordEmailWorker struct {
	river.WorkerDefaults[PasswordEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *passwordEmailWorker) Work(ctx context.Context, job *river.Job[PasswordEmailArgs]) error {
	q := store.New(w.pool)
	u, err := q.UserByEmail(ctx, job.Args.Email)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && u.DisabledAt != nil) {
		return nil
	}
	if err != nil {
		return err
	}
	life := ResetLinkLife
	if job.Args.Invite {
		life = InviteLinkLife
	}
	link, _, err := PasswordLink(ctx, q, w.cfg, u, life)
	if err != nil {
		return err
	}
	return w.send(ctx, passwordEmail(u, link, job.Args.Invite))
}

// PasswordLink creates a link for choosing a password, and returns when it expires. The token
// follows a #, so browsers never send it to servers and it stays out of access logs.
func PasswordLink(ctx context.Context, q *store.Queries, cfg config.Config, u store.User, life time.Duration) (string, time.Time, error) {
	domain, err := q.Domain(ctx, u.BranchID)
	if err != nil {
		return "", time.Time{}, err
	}
	token, hash := auth.NewToken()
	expires := time.Now().Add(life)
	err = q.CreatePasswordToken(ctx, store.CreatePasswordTokenParams{TokenHash: hash, UserID: u.ID, ExpiresAt: expires})
	return cfg.SiteURL(domain) + "/set-password#" + token, expires, err
}

type assignmentEmailWorker struct {
	river.WorkerDefaults[enroll.AssignmentEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *assignmentEmailWorker) Work(ctx context.Context, job *river.Job[enroll.AssignmentEmailArgs]) error {
	q := store.New(w.pool)
	a, err := q.AssignmentEmail(ctx, store.AssignmentEmailParams{UserID: job.Args.UserID, CourseID: job.Args.CourseID})
	if errors.Is(err, pgx.ErrNoRows) {
		// Unassigned, completed or disabled in the meantime.
		return nil
	}
	if err != nil {
		return err
	}
	first, err := enroll.First(ctx, q, job.Args.UserID, job.Args.CourseID)
	if err != nil {
		return err
	}
	return w.send(ctx, assignmentEmail(a, first, w.cfg.SiteURL(a.Domain), w.cfg.Location))
}

type pathEmailWorker struct {
	river.WorkerDefaults[enroll.PathEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *pathEmailWorker) Work(ctx context.Context, job *river.Job[enroll.PathEmailArgs]) error {
	p, err := store.New(w.pool).PathEmail(ctx, store.PathEmailParams{UserID: job.Args.UserID, PathID: job.Args.PathID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return w.send(ctx, pathEmail(p, w.cfg.SiteURL(p.Domain), w.cfg.Location))
}

type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "cleanup" }

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	pool    *pgxpool.Pool
	cfg     config.Config
	jobs    *Client
	storage files.Storage
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	q := store.New(w.pool)
	return errors.Join(q.DeleteExpiredSessions(ctx), q.DeleteExpiredPasswordTokens(ctx), q.DeleteExpiredConnections(ctx), q.DeleteOldSignups(ctx), q.DeleteSignupsOfUsers(ctx),
		w.unusedFiles(ctx, q), w.expiredAttempts(ctx, q))
}

// expiredAttempts grades quizzes whose time ran out while the learner was away.
func (w *cleanupWorker) expiredAttempts(ctx context.Context, q *store.Queries) error {
	attempts, err := q.ExpiredAttempts(ctx)
	if err != nil {
		return err
	}
	for _, a := range attempts {
		err := enroll.Run(ctx, w.pool, w.jobs, w.cfg.Location, func(c *enroll.Changes) error {
			c.TrackCompletions = w.cfg.XAPIURL != ""
			return c.FinishQuiz(ctx, store.QuizAttempt{ID: a.ID, UserID: a.UserID, CourseID: a.CourseID}, nil)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// unusedFiles removes uploads that were never finished, and those that learners never handed in.
func (w *cleanupWorker) unusedFiles(ctx context.Context, q *store.Queries) error {
	ids, err := q.TakeUnusedFiles(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := errors.Join(w.storage.Delete(ctx, id), w.storage.Delete(ctx, files.AsPDF(store.File{ID: id}).ID)); err != nil {
			return err
		}
		if err := q.DeleteUnfinishedFile(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
