package jobs

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/testdb"
)

func TestRenewals(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	client, err := NewClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (branch_id, email, name, role, locale) SELECT 1, n || '@example.com', n, 'learner', 'vi'
			FROM unnest('{soon,later,expired,disabled,replaced,unfinished,removed}'::text[]) n;
		UPDATE users SET disabled_at = now() WHERE name = 'disabled';
		INSERT INTO certificate_designs (content) VALUES ('{}');
		INSERT INTO courses (branch_id, owner_id, title, published_at, published_title, published_lesson_count, published_reassign_days)
			VALUES (1, 1, '', now(), 'Safety', 1, 30), (1, 1, '', now(), 'Fire', 1, NULL);
		INSERT INTO enrollments (user_id, course_id, lessons_done, completed_at, due_at, reminded_on)
			SELECT u.id, c.id, 1, CASE WHEN u.name <> 'unfinished' THEN now() - interval '340 days' END, now() - interval '350 days', '2026-01-01'
			FROM users u, courses c WHERE u.name <> 'removed';
		INSERT INTO certificates (code, user_id, course_id, design_id, name, title, issued_at, expires_at)
			SELECT u.name || c.id, u.id, c.id, 1, u.name, 'Safety', now() - interval '340 days',
				now() + CASE u.name WHEN 'later' THEN 31 WHEN 'expired' THEN -5 ELSE 25 END * interval '1 day'
			FROM users u, courses c;
		INSERT INTO certificates (code, user_id, course_id, design_id, name, title, issued_at, expires_at)
			SELECT 'new', u.id, 1, 1, u.name, 'Safety', now(), now() + interval '1 year' FROM users u WHERE u.name = 'replaced'`); err != nil {
		t.Fatal(err)
	}
	w := &renewWorker{pool: pool, cfg: config.Config{BaseURL: "https://lms.example.com", Location: loc}, jobs: client}
	// The second time, there is nothing left to do.
	for range 2 {
		if err := w.renew(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var got string
	if err := pool.QueryRow(ctx, `SELECT string_agg(concat_ws(' ', u.name, e.course_id, e.lessons_done, (e.due_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::text = $1, e.reminded_on), ', ' ORDER BY u.id)
		FROM enrollments e JOIN users u ON u.id = e.user_id WHERE e.assigned_at = (SELECT max(renewed_at) FROM certificates) AND e.completed_at IS NULL`,
		time.Now().In(loc).AddDate(0, 0, 30).Format(time.DateOnly)+" 23:59:59").Scan(&got); err != nil {
		t.Fatal(err)
	}
	// Someone whose certificate has expired already gets some time as well.
	if want := "soon 1 0 f, expired 1 0 t"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	var event string
	if err := pool.QueryRow(ctx, "SELECT string_agg(concat_ws('|', actor_name, action, target_name, details), ' ') FROM events").Scan(&event); err != nil ||
		event != `|course.renewed|Safety|{"count": 2, "names": ["soon", "expired"]}` {
		t.Errorf("logged %s, %v", event, err)
	}

	var sent []Message
	mail := &assignmentEmailWorker{pool: pool, cfg: w.cfg, send: func(_ context.Context, m Message) error {
		sent = append(sent, m)
		return nil
	}}
	rows, err := pool.Query(ctx, "SELECT (args->>'user_id')::bigint FROM river_job ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	for _, id := range ids {
		if err := mail.Work(ctx, &river.Job[enroll.AssignmentEmailArgs]{Args: enroll.AssignmentEmailArgs{UserID: id, CourseID: 1}}); err != nil {
			t.Fatal(err)
		}
	}
	if len(sent) != 2 || !strings.Contains(sent[0].Body, "hết hạn ngày "+time.Now().In(loc).AddDate(0, 0, 25).Format("02/01/2006")) ||
		!strings.Contains(sent[1].Body, "đã hết hạn ngày") || sent[0].Subject != "Gia hạn chứng chỉ: Safety" {
		t.Errorf("sent %+v", sent)
	}
}
