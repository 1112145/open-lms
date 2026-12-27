package jobs

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/testdb"
)

func TestReminders(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
		INSERT INTO users (branch_id, email, name, role, locale) VALUES (1, 'boss@example.com', 'Bảo', 'learner', 'vi');
		INSERT INTO users (branch_id, email, name, role, manager_id) VALUES (1, 'an@example.com', 'An', 'learner', 1), (1, 'ba@example.com', 'Ba', 'learner', 1);
		INSERT INTO courses (branch_id, owner_id, title, published_at, published_title, published_lesson_count)
			VALUES (1, 1, '', now(), 'Safety', 1), (1, 1, '', now(), 'Fire', 1)`)
	cfg := config.Config{BaseURL: "https://lms.example.com", Location: loc}
	w := &remindWorker{pool: pool, cfg: cfg, jobs: client}
	due := time.Date(2030, 3, 20, 23, 59, 59, 0, loc)
	// run moves to a day and returns who gets an email.
	run := func(now time.Time) string {
		t.Helper()
		if err := w.remind(ctx, now); err != nil {
			t.Fatal(err)
		}
		var got string
		if err := pool.QueryRow(ctx, "SELECT coalesce(string_agg(kind || coalesce(args->>'user_id', args->>'manager_id'), ' ' ORDER BY kind, id), '') FROM river_job").Scan(&got); err != nil {
			t.Fatal(err)
		}
		exec("DELETE FROM river_job")
		return strings.ReplaceAll(got, "_email", "")
	}
	at := func(day int) time.Time { return time.Date(2030, 3, day, 8, 5, 0, 0, loc) }
	exec("INSERT INTO enrollments (user_id, course_id, assigned_at, due_at) VALUES (2, 1, $1, $2), (2, 2, $1, $2), (3, 1, $1, $2)", at(1), due)
	exec("UPDATE enrollments SET completed_at = now() WHERE user_id = 3")

	for _, step := range []struct {
		day  int
		want string
	}{
		{12, ""},
		// One email, although two courses are due.
		{13, "reminder2"},
		{13, ""},
		{18, ""},
		{19, "reminder2"},
		{20, ""},
		// The first day after the due date, and then once a week.
		{21, "overdue1 reminder2"},
		{27, ""},
		// Nothing ran on the 28th.
		{29, "overdue1 reminder2"},
		{30, ""},
	} {
		if got := run(at(step.day)); got != step.want {
			t.Errorf("on day %d: %q, want %q", step.day, got, step.want)
		}
	}

	// A new due date starts again, but days before the course was assigned do not count.
	exec("UPDATE enrollments SET due_at = $1", time.Date(2030, 4, 30, 23, 59, 59, 0, loc))
	exec("UPDATE enrollments SET assigned_at = $1 WHERE course_id = 2", time.Date(2030, 4, 25, 0, 0, 0, 0, loc))
	exec("DELETE FROM enrollments WHERE course_id = 1")
	for day, want := range map[int]string{26: "", 29: "reminder2"} {
		if got := run(time.Date(2030, 4, day, 12, 0, 0, 0, loc)); got != want {
			t.Errorf("after assigning it late, on day %d: %q, want %q", day, got, want)
		}
	}
	// It is not the learner's turn while work waits for a grade. The author of the course hears
	// about that once a day.
	exec("INSERT INTO submissions (user_id, course_id, lesson_id, submitted_at, body) VALUES (2, 2, 1, now(), '')")
	exec("UPDATE enrollments SET handed_in = true WHERE user_id = 2 AND course_id = 2")
	for _, step := range []struct {
		day, hour int
		want      string
	}{{8, 8, ""}, {8, 9, "grading1"}, {8, 10, ""}, {9, 8, "grading1"}, {10, 8, "overdue1 reminder2"}} {
		switch {
		case step.hour == 9:
			exec("UPDATE users SET role = 'instructor' WHERE id = 1")
		case step.day == 10:
			exec("UPDATE submissions SET graded_at = now(), score = 1")
			exec("UPDATE enrollments SET handed_in = false")
		}
		if got := run(time.Date(2030, 5, step.day, step.hour, 0, 0, 0, loc)); got != step.want {
			t.Errorf("with work to grade, on day %d at %d: %q, want %q", step.day, step.hour, got, step.want)
		}
	}

	exec("UPDATE branches SET overdue_every = 0, reminder_days = '{}'")
	exec("UPDATE enrollments SET reminded_on = NULL")
	if got := run(time.Date(2030, 5, 10, 12, 0, 0, 0, loc)); got != "" {
		t.Errorf("reminders are off, but got %q", got)
	}
}

func TestReminderEmails(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (branch_id, email, name, role, locale) VALUES (1, 'boss@example.com', 'Bảo', 'learner', 'vi');
		INSERT INTO users (branch_id, email, name, role, manager_id) VALUES (1, 'an@example.com', 'An', 'learner', 1);
		INSERT INTO courses (branch_id, owner_id, title, published_at, published_title, published_lesson_count)
			VALUES (1, 1, '', now(), 'Safety', 1), (1, 1, '', now(), 'Fire', 1), (1, 1, '', now(), 'Later', 1), (1, 1, '', now(), 'Done', 1);
		INSERT INTO enrollments (user_id, course_id, due_at, completed_at) VALUES
			(2, 1, now() - interval '3 days', NULL), (2, 2, now() + interval '3 days', NULL),
			(2, 3, now() + interval '30 days', NULL), (2, 4, now() - interval '3 days', now())`); err != nil {
		t.Fatal(err)
	}
	var sent []Message
	send := func(_ context.Context, m Message) error {
		sent = append(sent, m)
		return nil
	}
	cfg := config.Config{BaseURL: "https://lms.example.com", Location: time.UTC}
	learner := &reminderEmailWorker{pool: pool, cfg: cfg, send: send}
	manager := &overdueEmailWorker{pool: pool, cfg: cfg, send: send}
	work := func() {
		t.Helper()
		sent = nil
		if err := learner.Work(ctx, &river.Job[ReminderEmailArgs]{Args: ReminderEmailArgs{UserID: 2}}); err != nil {
			t.Fatal(err)
		}
		if err := manager.Work(ctx, &river.Job[OverdueEmailArgs]{Args: OverdueEmailArgs{ManagerID: 1}}); err != nil {
			t.Fatal(err)
		}
	}
	work()
	past, future := time.Now().UTC().AddDate(0, 0, -3), time.Now().UTC().AddDate(0, 0, 3)
	want := []Message{
		{To: "an@example.com", Subject: "You have overdue courses", Body: fmt.Sprintf("Hello An,\n\nThese courses are overdue:\n\n- Safety, due %s\n  https://lms.example.com/learn/1\n\n"+
			"These courses are due soon:\n\n- Fire, due %s\n  https://lms.example.com/learn/2\n", past.Format("2 January 2006"), future.Format("2 January 2006"))},
		{To: "boss@example.com", Subject: "Khóa học quá hạn trong đội của bạn", Body: fmt.Sprintf("Chào Bảo,\n\nNhững người báo cáo cho bạn có khóa học đã quá hạn:\n\n"+
			"- An: Safety, hạn %s\n\nXem tiến độ của cả đội tại đây:\n\nhttps://lms.example.com/team\n", past.Format("02/01/2006"))},
	}
	if len(sent) != 2 || sent[0] != want[0] || sent[1] != want[1] {
		t.Errorf("got  %+v\nwant %+v", sent, want)
	}
	// Work that waits for a grade is not overdue.
	if _, err := pool.Exec(ctx, "UPDATE enrollments SET handed_in = true WHERE user_id = 2 AND course_id = 1"); err != nil {
		t.Fatal(err)
	}
	if work(); len(sent) != 1 || strings.Contains(sent[0].Body, "Safety") {
		t.Errorf("handed in, but still sent %+v", sent)
	}
	// Nobody hears about something that is done by the time the email is sent.
	if _, err := pool.Exec(ctx, "UPDATE enrollments SET completed_at = now()"); err != nil {
		t.Fatal(err)
	}
	if work(); len(sent) != 0 {
		t.Errorf("still sent %+v", sent)
	}
}
