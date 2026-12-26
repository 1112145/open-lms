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
	"github.com/1112145/open-lms/internal/db/store"
)

type Client = river.Client[pgx.Tx]

// NewClient returns a client that can only add jobs.
func NewClient(pool *pgxpool.Pool) (*Client, error) {
	return river.NewClient(riverpgxv5.New(pool), &river.Config{})
}

// NewWorker returns a client that also runs jobs once started.
func NewWorker(pool *pgxpool.Pool, baseURL string, send SendFunc) (*Client, error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &passwordEmailWorker{pool: pool, baseURL: baseURL, send: send})
	river.AddWorker(workers, &cleanupWorker{pool: pool})
	return river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:  slog.Default(),
		Workers: workers,
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}},
		PeriodicJobs: []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true})},
	})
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
	pool    *pgxpool.Pool
	baseURL string
	send    SendFunc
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
	link, err := PasswordLink(ctx, q, w.baseURL, u.ID, life)
	if err != nil {
		return err
	}
	return w.send(ctx, passwordEmail(u, link, job.Args.Invite))
}

// PasswordLink creates a link for choosing a password. The token follows a #, so browsers
// never send it to servers and it stays out of access logs.
func PasswordLink(ctx context.Context, q *store.Queries, baseURL string, userID int64, life time.Duration) (string, error) {
	token, hash := auth.NewToken()
	err := q.CreatePasswordToken(ctx, store.CreatePasswordTokenParams{
		TokenHash: hash, UserID: userID, ExpiresAt: time.Now().Add(life),
	})
	return baseURL + "/set-password#" + token, err
}

type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "cleanup" }

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	pool *pgxpool.Pool
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	q := store.New(w.pool)
	return errors.Join(q.DeleteExpiredSessions(ctx), q.DeleteExpiredPasswordTokens(ctx))
}
