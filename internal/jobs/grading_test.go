package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/testdb"
)

func TestGradingEmails(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (branch_id, email, name, role, locale) VALUES (1, 'teacher@example.com', 'Bảo', 'instructor', 'vi'),
			(1, 'an@example.com', 'An', 'learner', 'en'), (1, 'left@example.com', 'Left', 'learner', 'en');
		UPDATE users SET disabled_at = now() WHERE id = 3;
		INSERT INTO courses (branch_id, owner_id, title, published_at, published_title) VALUES (1, 1, '', now(), 'Safety'), (1, 1, '', now(), 'Fire');
		INSERT INTO published_lessons (course_id, lesson_id, position, chapter_title, title, kind, body, url, must_play)
			VALUES (1, 1, 1, '', 'Report', 'assignment', '', '', false), (2, 2, 1, '', 'Plan', 'assignment', '', '', false);
		INSERT INTO enrollments (user_id, course_id) VALUES (2, 1), (3, 1), (3, 2);
		INSERT INTO submissions (user_id, course_id, lesson_id, submitted_at, body) VALUES
			(2, 1, 1, '2026-12-20 18:00Z', ''), (3, 1, 1, '2026-12-19 18:00Z', ''), (3, 2, 2, '2026-12-19 18:00Z', '')`); err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	var sent []Message
	send := func(_ context.Context, m Message) error {
		sent = append(sent, m)
		return nil
	}
	cfg := config.Config{BaseURL: "https://lms.example.com", Location: loc}
	teacher := &gradingEmailWorker{pool: pool, cfg: cfg, send: send}
	learner := &gradedEmailWorker{pool: pool, cfg: cfg, send: send}
	check := func(want ...Message) {
		t.Helper()
		sent = nil
		if err := teacher.Work(ctx, &river.Job[GradingEmailArgs]{Args: GradingEmailArgs{UserID: 1}}); err != nil {
			t.Fatal(err)
		}
		if err := learner.Work(ctx, &river.Job[GradedEmailArgs]{Args: GradedEmailArgs{SubmissionID: 1}}); err != nil {
			t.Fatal(err)
		}
		if len(sent) != len(want) {
			t.Fatalf("sent %+v", sent)
		}
		for i := range want {
			if sent[i] != want[i] {
				t.Errorf("got  %+v\nwant %+v", sent[i], want[i])
			}
		}
	}
	// Work of people who can no longer sign in is not counted.
	check(Message{To: "teacher@example.com", Subject: "Có bài nộp đang chờ chấm", Body: "Chào Bảo,\n\nHọc viên đã nộp bài cho các khóa học sau:\n\n" +
		"- Safety: 1 bài, sớm nhất từ 21/12/2026\n  https://lms.example.com/courses/1?tab=submissions\n"})
	grade := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, "UPDATE submissions SET graded_at = now(), "+sql+" WHERE id = 1"); err != nil {
			t.Fatal(err)
		}
	}
	grade("score = 40, feedback = 'Add the numbers.'")
	check(Message{To: "an@example.com", Subject: "Please hand in your work again: Report", Body: "Hello An,\n\nYour work for \"Report\" in the course \"Safety\" has been graded. " +
		"With 40% it has not passed yet.\n\nFeedback:\n\nAdd the numbers.\n\nHand it in again here:\n\nhttps://lms.example.com/learn/1/1\n"})
	grade("score = 80, passed = true, feedback = ''")
	check(Message{To: "an@example.com", Subject: "Passed: Report", Body: "Hello An,\n\nYour work for \"Report\" in the course \"Safety\" has been graded. " +
		"You passed with 80%.\n\nGo on here:\n\nhttps://lms.example.com/learn/1/1\n"})
}
