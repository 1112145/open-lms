package jobs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
)

// AnnouncementEmailArgs sends an announcement to one person.
type AnnouncementEmailArgs struct {
	AnnouncementID int64 `json:"announcement_id"`
	UserID         int64 `json:"user_id"`
}

func (AnnouncementEmailArgs) Kind() string { return "announcement_email" }

type announcementEmailWorker struct {
	river.WorkerDefaults[AnnouncementEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *announcementEmailWorker) Work(ctx context.Context, job *river.Job[AnnouncementEmailArgs]) error {
	a, err := store.New(w.pool).AnnouncementEmail(ctx, store.AnnouncementEmailParams{ID: job.Args.AnnouncementID, UserID: job.Args.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		// Deleted, or the user was disabled in the meantime.
		return nil
	}
	if err != nil {
		return err
	}
	body := hello(a.Locale, a.Name)
	if a.Body != "" {
		body += a.Body + "\n\n"
	}
	return w.send(ctx, Message{To: a.Email, Subject: a.Title,
		Body: body + pick(a.Locale, "All announcements:", "Tất cả thông báo:") + "\n\n" + w.cfg.SiteURL(a.Domain) + "/announcements\n"})
}
