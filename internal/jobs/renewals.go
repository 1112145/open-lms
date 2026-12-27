package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
)

// RenewArgs assigns courses again whose certificates expire soon.
type RenewArgs struct{}

func (RenewArgs) Kind() string { return "renew" }

type renewWorker struct {
	river.WorkerDefaults[RenewArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	jobs *Client
}

func (w *renewWorker) Work(ctx context.Context, _ *river.Job[RenewArgs]) error {
	// People get an email, which should not arrive at night.
	if time.Now().In(w.cfg.Location).Hour() < RemindFrom {
		return nil
	}
	return w.renew(ctx)
}

func (w *renewWorker) renew(ctx context.Context) error {
	courses, err := store.New(w.pool).CoursesToRenew(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range courses {
		errs = append(errs, pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
			return enroll.In(tx, w.jobs, w.cfg.Location).Renew(ctx, id)
		}))
	}
	return errors.Join(errs...)
}
