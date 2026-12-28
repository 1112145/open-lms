package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/convert"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/files"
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
		waiting, err := store.New(tx).WaitingFiles(ctx, store.WaitingFilesParams{Videos: w.cfg.VideoURL != "", Documents: w.cfg.OfficeURL != ""})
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
		view, url := files.Converter(cfg, f)
		if url == "" || f.View == nil || *f.View != files.Waiting {
			continue
		}
		queue := documentQueue
		if view == files.HLS {
			queue = videoQueue
		}
		add = append(add, river.InsertManyParams{Args: ViewArgs{FileID: f.ID}, InsertOpts: &river.InsertOpts{Queue: queue}})
	}
	if len(add) == 0 {
		return nil
	}
	_, err := client.InsertManyTx(ctx, tx, add)
	return err
}

// ViewArgs makes what pages show instead of a file.
type ViewArgs struct {
	FileID uuid.UUID `json:"file_id"`
}

func (ViewArgs) Kind() string { return "view" }

func (ViewArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, UniqueOpts: oneWaiting.UniqueOpts}
}

const (
	documentQueue = "documents"
	videoQueue    = "videos"
	maxDocument   = 200 << 20
)

type viewWorker struct {
	river.WorkerDefaults[ViewArgs]
	pool    *pgxpool.Pool
	cfg     config.Config
	storage files.Storage
}

func (w *viewWorker) Timeout(job *river.Job[ViewArgs]) time.Duration {
	if job.Queue == videoQueue {
		return 12 * time.Hour
	}
	return 10 * time.Minute
}

func (w *viewWorker) Work(ctx context.Context, job *river.Job[ViewArgs]) error {
	q := store.New(w.pool)
	f, err := q.WaitingFile(ctx, job.Args.FileID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	view, url := files.Converter(w.cfg, f)
	if url == "" {
		return nil
	}
	if err := w.convert(ctx, f, view, url); err != nil {
		var bad *convert.Error
		if !errors.As(err, &bad) || !bad.Final && job.Attempt < job.MaxAttempts {
			return err
		}
		slog.Warn("a file stays as it is", "file", f.ID, "error", err)
		view = files.Failed
	}
	return q.SetFileView(ctx, store.SetFileViewParams{ID: f.ID, View: view})
}

// convert stores what the converter makes of a file.
func (w *viewWorker) convert(ctx context.Context, f store.File, view, url string) error {
	if view == files.PDF && f.Size > maxDocument {
		return &convert.Error{Final: true, Message: "too large"}
	}
	file, err := w.storage.Open(ctx, f.ID)
	if err != nil {
		return err
	}
	defer file.Close()
	if view == files.HLS {
		return convert.Video(ctx, url, file, func(name string, content io.Reader) error {
			part, ok := files.Part(f, name)
			if !ok {
				return fmt.Errorf("unknown part %q", name)
			}
			return w.storage.Put(ctx, part.ID, content)
		})
	}
	pdf, err := convert.Document(ctx, url, f.Name, file)
	if err != nil {
		return err
	}
	defer pdf.Close()
	return w.storage.Put(ctx, files.AsPDF(f).ID, pdf)
}
