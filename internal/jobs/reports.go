package jobs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/report"
	"github.com/1112145/open-lms/internal/sheet"
)

// ReportsArgs looks for saved reports that are sent today.
type ReportsArgs struct{}

func (ReportsArgs) Kind() string { return "reports" }

type reportsWorker struct {
	river.WorkerDefaults[ReportsArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	jobs *Client
}

func (w *reportsWorker) Work(ctx context.Context, _ *river.Job[ReportsArgs]) error {
	now := time.Now().In(w.cfg.Location)
	if now.Hour() < RemindFrom {
		return nil
	}
	return w.queue(ctx, now)
}

// queue sends a report once, even if there was no worker on several of its days.
func (w *reportsWorker) queue(ctx context.Context, now time.Time) error {
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		due, err := q.DueReports(ctx, pgtype.Date{Time: report.Next("day", 0, now), Valid: true})
		if err != nil {
			return err
		}
		var emails []river.InsertManyParams
		for _, d := range due {
			if report.Allowed(d.User) {
				emails = append(emails, ReportEmails(d.Report)...)
			}
			next := report.Next(d.Report.Every, int(d.Report.OnDay), now.AddDate(0, 0, 1))
			if err := q.SetReportDate(ctx, store.SetReportDateParams{ID: d.Report.ID, NextOn: pgtype.Date{Time: next, Valid: true}}); err != nil {
				return err
			}
		}
		if len(emails) == 0 {
			return nil
		}
		_, err = w.jobs.InsertManyTx(ctx, tx, emails)
		return err
	})
}

// ReportEmails returns the jobs that send a report to all its recipients.
func ReportEmails(r store.Report) []river.InsertManyParams {
	var out []river.InsertManyParams
	for _, id := range r.RecipientIds {
		out = append(out, river.InsertManyParams{Args: ReportEmailArgs{BranchID: r.BranchID, ReportID: r.ID, UserID: id}})
	}
	return out
}

// ReportEmailArgs sends a saved report to one person.
type ReportEmailArgs struct {
	BranchID int64 `json:"branch_id"`
	ReportID int64 `json:"report_id"`
	UserID   int64 `json:"user_id"`
}

func (ReportEmailArgs) Kind() string { return "report_email" }

// InsertOpts gives large reports their own queue, so that no other email waits for them.
func (ReportEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: reportQueue, UniqueOpts: oneWaiting.UniqueOpts}
}

const reportQueue = "reports"

type reportEmailWorker struct {
	river.WorkerDefaults[ReportEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *reportEmailWorker) Timeout(*river.Job[ReportEmailArgs]) time.Duration {
	return 15 * time.Minute
}

func (w *reportEmailWorker) Work(ctx context.Context, job *river.Job[ReportEmailArgs]) error {
	q := store.New(db.FreshPlans{DBTX: w.pool})
	to, err := q.Contact(ctx, job.Args.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := q.SavedReports(ctx, store.SavedReportsParams{BranchID: job.Args.BranchID, ID: &job.Args.ReportID})
	if err != nil {
		return err
	}
	// Deleted or changed in the meantime.
	if len(rows) == 0 || !slices.Contains(rows[0].Report.RecipientIds, to.ID) || !report.Allowed(rows[0].User) {
		return nil
	}
	r, now := rows[0].Report, time.Now().In(w.cfg.Location)
	write, err := report.Saved(ctx, q, report.Reader{Locale: to.Locale, Location: w.cfg.Location}, r, rows[0].User, now)
	if err != nil {
		return err
	}
	var file bytes.Buffer
	out, err := sheet.NewWriter(&file, r.Format)
	if err != nil {
		return err
	}
	totals, err := write(out)
	if err != nil {
		return err
	}
	return w.send(ctx, reportEmail(to, r, rows[0].User.Name, totals, file.Bytes(), now))
}

// maxAttachment is about 10 MB in an email, which most mail servers accept.
const maxAttachment = 7 << 20

func reportEmail(to store.ContactRow, r store.Report, owner string, t report.Totals, file []byte, now time.Time) Message {
	text := func(en, vi string) string { return pick(to.Locale, en, vi) }
	m := Message{To: to.Email, Subject: text("Report: ", "Báo cáo: ") + r.Name, Body: hello(to.Locale, to.Name) +
		fmt.Sprintf(text("Here is the report \"%s\" of %s.", "Đây là báo cáo \"%s\" ngày %s."), r.Name, day(now, now.Location(), to.Locale)) + "\n\n"}
	switch {
	case t.Rows == 0:
		m.Body += text("Nothing matches it today, so there is no file.", "Hôm nay không có mục nào khớp nên không có tệp đính kèm.")
	case len(file) > maxAttachment:
		m.Body += counts(to.Locale, r, t) + fmt.Sprintf(text(
			"The full list is too large for an email. %s can download it, or limit the report to a course or a group.",
			"Danh sách đầy đủ quá lớn để gửi qua email. %s có thể tải về, hoặc giới hạn báo cáo theo khóa học hay nhóm."), owner)
	default:
		m.Body += counts(to.Locale, r, t) + text("The full list is in the attached file.", "Danh sách đầy đủ nằm trong tệp đính kèm.")
		m.File = &Attachment{Name: report.FileName(r.Name, r.Format, now), Type: sheet.ContentType(r.Format), Content: file}
	}
	m.Body += "\n\n" + fmt.Sprintf(text("%s set up this report and chose you to receive it.", "%s đã tạo báo cáo này và chọn bạn là người nhận."), owner) + "\n"
	return m
}

// counts names only what the report shows. A list of completed courses says nothing about
// overdue ones, for example.
func counts(locale string, r store.Report, t report.Totals) string {
	line := func(en, vi string, n int) string { return fmt.Sprintf("%s: %d\n", pick(locale, en, vi), n) }
	overdue := line("Overdue", "Quá hạn", t.Overdue)
	var out string
	switch r.Content + " " + r.Status {
	case "progress ":
		out = line("Assigned courses", "Lượt giao khóa học", t.Rows) + line("Completed", "Đã hoàn thành", t.Completed) + overdue
	case "progress completed":
		out = line("Completed", "Đã hoàn thành", t.Rows)
	case "progress open":
		out = line("Not completed", "Chưa hoàn thành", t.Rows) + overdue
	case "progress overdue":
		out = overdue
	case "certificates valid":
		out = line("Valid certificates", "Chứng chỉ còn hạn", t.Rows)
	case "certificates expired":
		out = line("Expired certificates", "Chứng chỉ hết hạn", t.Rows)
	default:
		out = line("Certificates", "Chứng chỉ", t.Rows) + line("Expired", "Đã hết hạn", t.Expired)
	}
	return out + "\n"
}
