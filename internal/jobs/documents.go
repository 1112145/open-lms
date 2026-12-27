package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/files"
	"github.com/1112145/open-lms/internal/office"
)

// ViewsArgs looks for files that pages cannot show yet although nobody is working on them, for
// example because they were uploaded before there was a converter, or while it was out of order.
type ViewsArgs struct{}

func (ViewsArgs) Kind() string { return "views" }

type viewsWorker struct {
	river.WorkerDefaults[ViewsArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	jobs *Client
}

func (w *viewsWorker) Work(ctx context.Context, _ *river.Job[ViewsArgs]) error {
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		waiting, err := store.New(tx).WaitingFiles(ctx)
		if err != nil {
			return err
		}
		return AddViews(ctx, tx, w.jobs, w.cfg, waiting...)
	})
}

// AddViews adds the jobs that make something to show of files, if there is a converter.
func AddViews(ctx context.Context, tx pgx.Tx, client *Client, cfg config.Config, list ...store.File) error {
	var add []river.InsertManyParams
	for _, f := range list {
		if cfg.OfficeURL != "" && f.View != nil && *f.View == files.Waiting {
			add = append(add, river.InsertManyParams{Args: DocumentArgs{FileID: f.ID}})
		}
	}
	if len(add) == 0 {
		return nil
	}
	_, err := client.InsertManyTx(ctx, tx, add)
	return err
}

// DocumentArgs makes the PDF of a document.
type DocumentArgs struct {
	FileID uuid.UUID `json:"file_id"`
}

func (DocumentArgs) Kind() string { return "document" }

func (DocumentArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: documentQueue, MaxAttempts: 5, UniqueOpts: oneWaiting.UniqueOpts}
}

const (
	documentQueue = "documents"
	maxDocument   = 200 << 20
)

type documentWorker struct {
	river.WorkerDefaults[DocumentArgs]
	pool    *pgxpool.Pool
	cfg     config.Config
	storage files.Storage
}

func (w *documentWorker) Timeout(*river.Job[DocumentArgs]) time.Duration { return 10 * time.Minute }

func (w *documentWorker) Work(ctx context.Context, job *river.Job[DocumentArgs]) error {
	q := store.New(w.pool)
	f, err := q.WaitingFile(ctx, job.Args.FileID)
	if errors.Is(err, pgx.ErrNoRows) || w.cfg.OfficeURL == "" {
		return nil
	}
	if err != nil {
		return err
	}
	view := files.PDF
	if err := w.convert(ctx, f); err != nil {
		var bad *office.Error
		if !errors.As(err, &bad) || !bad.Final && job.Attempt < job.MaxAttempts {
			return err
		}
		slog.Warn("a document cannot be shown on pages", "file", f.ID, "error", err)
		view = files.Failed
	}
	return q.SetFileView(ctx, store.SetFileViewParams{ID: f.ID, View: view})
}

func (w *documentWorker) convert(ctx context.Context, f store.File) error {
	if f.Size > maxDocument {
		return &office.Error{Final: true, Message: "too large"}
	}
	file, err := w.storage.Open(ctx, f.ID)
	if err != nil {
		return err
	}
	defer file.Close()
	pdf, err := office.Convert(ctx, w.cfg.OfficeURL, f.Name, file)
	if err != nil {
		return err
	}
	defer pdf.Close()
	return w.storage.Put(ctx, files.AsPDF(f).ID, pdf)
}
