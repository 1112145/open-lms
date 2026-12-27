package jobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
)

// GradedEmailArgs tells a learner how their work was graded.
type GradedEmailArgs struct {
	SubmissionID int64 `json:"submission_id"`
}

func (GradedEmailArgs) Kind() string { return "graded_email" }

type gradedEmailWorker struct {
	river.WorkerDefaults[GradedEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *gradedEmailWorker) Work(ctx context.Context, job *river.Job[GradedEmailArgs]) error {
	g, err := store.New(w.pool).GradedEmail(ctx, job.Args.SubmissionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return w.send(ctx, gradedEmail(g, w.cfg.SiteURL(g.Domain)))
}

func gradedEmail(g store.GradedEmailRow, site string) Message {
	m := Message{To: g.Email, Subject: pick(g.Locale, "Passed: ", "Đạt: ") + g.Lesson}
	result := pick(g.Locale, "Your work for \"%s\" in the course \"%s\" has been graded. You passed with %d%%.",
		"Bài nộp \"%s\" trong khóa học \"%s\" đã được chấm. Bạn đạt với %d%% điểm.")
	link := pick(g.Locale, "Go on here:", "Học tiếp tại đây:")
	if !g.Passed {
		m.Subject = pick(g.Locale, "Please hand in your work again: ", "Bạn cần nộp lại bài: ") + g.Lesson
		result = pick(g.Locale, "Your work for \"%s\" in the course \"%s\" has been graded. With %d%% it has not passed yet.",
			"Bài nộp \"%s\" trong khóa học \"%s\" đã được chấm. Bài được %d%% điểm nên chưa đạt.")
		link = pick(g.Locale, "Hand it in again here:", "Nộp lại bài tại đây:")
	}
	m.Body = hello(g.Locale, g.Name) + fmt.Sprintf(result, g.Lesson, g.Course, g.Score) + "\n\n"
	if g.Feedback != "" {
		m.Body += pick(g.Locale, "Feedback:", "Nhận xét:") + "\n\n" + g.Feedback + "\n\n"
	}
	m.Body += link + fmt.Sprintf("\n\n%s/learn/%d/%d\n", site, g.CourseID, g.LessonID)
	return m
}

// GradingEmailArgs tells the author of courses which work waits for a grade.
type GradingEmailArgs struct {
	UserID int64 `json:"user_id"`
}

func (GradingEmailArgs) Kind() string                 { return "grading_email" }
func (GradingEmailArgs) InsertOpts() river.InsertOpts { return oneWaiting }

type gradingEmailWorker struct {
	river.WorkerDefaults[GradingEmailArgs]
	pool *pgxpool.Pool
	cfg  config.Config
	send SendFunc
}

func (w *gradingEmailWorker) Work(ctx context.Context, job *river.Job[GradingEmailArgs]) error {
	q := store.New(w.pool)
	to, err := q.Contact(ctx, job.Args.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	courses, err := q.WaitingByCourse(ctx, to.ID)
	if err != nil || len(courses) == 0 {
		// Graded in the meantime.
		return err
	}
	return w.send(ctx, gradingEmail(to, courses, w.cfg.SiteURL(to.Domain), w.cfg.Location))
}

func gradingEmail(to store.ContactRow, courses []store.WaitingByCourseRow, site string, loc *time.Location) Message {
	var list strings.Builder
	for _, c := range courses {
		fmt.Fprintf(&list, pick(to.Locale, "- %s: %d, the oldest from %s\n", "- %s: %d bài, sớm nhất từ %s\n"), c.Title, c.Waiting, day(c.Since, loc, to.Locale))
		fmt.Fprintf(&list, "  %s/courses/%d?tab=submissions\n", site, c.ID)
	}
	return Message{To: to.Email, Subject: pick(to.Locale, "Work is waiting for a grade", "Có bài nộp đang chờ chấm"),
		Body: hello(to.Locale, to.Name) + pick(to.Locale, "Learners have handed in work for these courses:", "Học viên đã nộp bài cho các khóa học sau:") +
			"\n\n" + list.String()}
}
