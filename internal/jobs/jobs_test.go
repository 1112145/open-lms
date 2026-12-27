package jobs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/files"
	"github.com/1112145/open-lms/internal/testdb"
)

func TestPasswordEmail(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	q := store.New(pool)
	branch, err := q.MainBranchID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	u, err := q.CreateUser(ctx, store.CreateUserParams{BranchID: branch, Email: "an@example.com", Name: "An", Role: "learner", Locale: "vi"})
	if err != nil {
		t.Fatal(err)
	}
	var sent []Message
	w := &passwordEmailWorker{pool: pool, cfg: config.Config{BaseURL: "https://lms.example.com"}, send: func(_ context.Context, m Message) error {
		sent = append(sent, m)
		return nil
	}}
	work := func(email string) {
		t.Helper()
		if err := w.Work(ctx, &river.Job[PasswordEmailArgs]{Args: PasswordEmailArgs{Email: email, Invite: true}}); err != nil {
			t.Fatal(err)
		}
	}
	work("nobody@example.com")
	if len(sent) != 0 {
		t.Fatal("an unknown address got an email")
	}
	work("an@example.com")
	if len(sent) != 1 || !strings.Contains(sent[0].Body, "https://lms.example.com/set-password#") || !strings.Contains(sent[0].Body, "Chào An") {
		t.Fatalf("unexpected email: %+v", sent)
	}
	if _, err := pool.Exec(ctx, "UPDATE branches SET domain = 'hoc.example.vn'"); err != nil {
		t.Fatal(err)
	}
	work("an@example.com")
	if len(sent) != 2 || !strings.Contains(sent[1].Body, "https://hoc.example.vn/set-password#") {
		t.Fatalf("the email does not use the domain from the settings: %+v", sent)
	}
	if _, err := q.UpdateUser(ctx, store.UpdateUserParams{ID: u.ID, BranchID: branch, Name: "An", Role: "learner", Disabled: true}); err != nil {
		t.Fatal(err)
	}
	work("an@example.com")
	if len(sent) != 2 {
		t.Error("a disabled user got an email")
	}
}

func TestResetEmailsAreNotRepeated(t *testing.T) {
	pool := testdb.New(t, nil)
	c, err := NewClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	for i, wantSkipped := range []bool{false, true} {
		res, err := c.Insert(t.Context(), PasswordEmailArgs{Email: "an@example.com"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if res.UniqueSkippedAsDuplicate != wantSkipped {
			t.Errorf("request %d: skipped = %v", i+1, res.UniqueSkippedAsDuplicate)
		}
	}
}

func TestEncode(t *testing.T) {
	body := strings.Repeat("Xin chào, đây là nội dung dài. ", 20)
	m, err := mail.ReadMessage(bytes.NewReader(encode("lms@example.com", Message{To: "an@example.com", Subject: "Đặt lại mật khẩu", Body: body}, time.Now())))
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); s != "Đặt lại mật khẩu" {
		t.Errorf("subject: %q", s)
	}
	got, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, m.Body))
	if err != nil || string(got) != body {
		t.Errorf("body: %q, %v", got, err)
	}
}

// Talks to a minimal mail server, to check the whole exchange.
func TestSMTP(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	received := make(chan string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var got strings.Builder
		in := bufio.NewScanner(conn)
		fmt.Fprint(conn, "220 test\r\n")
		for data := false; in.Scan(); {
			line := in.Text()
			got.WriteString(line + "\n")
			switch {
			case data && line != ".":
			case line == "DATA":
				data = true
				fmt.Fprint(conn, "354 go\r\n")
			case line == "QUIT":
				fmt.Fprint(conn, "221 bye\r\n")
				received <- got.String()
				return
			default:
				data = false
				fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}()
	host, port, _ := net.SplitHostPort(l.Addr().String())
	send := SMTP(config.SMTP{Host: host, Port: port, From: "lms@example.com"})
	if err := send(t.Context(), Message{To: "an@example.com", Subject: "Hello", Body: "Body"}); err != nil {
		t.Fatal(err)
	}
	got := <-received
	for _, want := range []string{"MAIL FROM:<lms@example.com>", "RCPT TO:<an@example.com>", "Subject: Hello", "Qm9keQ=="} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestAssignmentEmail(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (branch_id, email, name, role, locale) VALUES (1, 'an@example.com', 'An', 'learner', 'vi');
		INSERT INTO courses (branch_id, owner_id, title, published_at, published_title, published_lesson_count)
			VALUES (1, 1, 'Draft title', now(), 'An toàn', 1);
		INSERT INTO enrollments (user_id, course_id, due_at) VALUES (1, 1, '2027-01-31T16:59:59Z')`); err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	var sent []Message
	w := &assignmentEmailWorker{pool: pool, cfg: config.Config{BaseURL: "https://lms.example.com", Location: loc}, send: func(_ context.Context, m Message) error {
		sent = append(sent, m)
		return nil
	}}
	job := &river.Job[enroll.AssignmentEmailArgs]{Args: enroll.AssignmentEmailArgs{UserID: 1, CourseID: 1}}
	if err := w.Work(ctx, job); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || !strings.HasSuffix(sent[0].Subject, "An toàn") || !strings.Contains(sent[0].Body, "31/01/2027") ||
		!strings.Contains(sent[0].Body, "https://lms.example.com/learn/1") {
		t.Fatalf("unexpected email: %+v", sent)
	}
	if _, err := pool.Exec(ctx, "UPDATE branches SET domain = 'hoc.example.vn'"); err != nil {
		t.Fatal(err)
	}
	if err := w.Work(ctx, job); err != nil || !strings.Contains(sent[len(sent)-1].Body, "https://hoc.example.vn/learn/1") {
		t.Fatalf("the email does not use the domain from the settings: %+v, %v", sent, err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM enrollments"); err != nil {
		t.Fatal(err)
	}
	if err := w.Work(ctx, job); err != nil || len(sent) != 2 {
		t.Errorf("someone who no longer has the course got an email: %v", err)
	}
}

func TestEmailsAboutSeveralCourses(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (branch_id, email, name, role, locale) VALUES (1, 'an@example.com', 'An', 'learner', 'en');
		INSERT INTO courses (branch_id, owner_id, title, published_at, published_title, published_lesson_count, published_requires)
			VALUES (1, 1, '', now(), 'Fire safety', 1, '{}'), (1, 1, '', now(), 'First aid', 1, '{1}');
		INSERT INTO enrollments (user_id, course_id) VALUES (1, 1), (1, 2);
		INSERT INTO paths (branch_id, owner_id, name) VALUES (1, 1, 'New staff');
		INSERT INTO path_courses (path_id, course_id, position) VALUES (1, 1, 1), (1, 2, 0);
		INSERT INTO path_enrollments (user_id, path_id, due_at) VALUES (1, 1, '2027-01-31T16:59:59Z')`); err != nil {
		t.Fatal(err)
	}
	var sent []Message
	send := func(_ context.Context, m Message) error {
		sent = append(sent, m)
		return nil
	}
	cfg := config.Config{BaseURL: "https://lms.example.com", Location: time.UTC}
	course := &assignmentEmailWorker{pool: pool, cfg: cfg, send: send}
	path := &pathEmailWorker{pool: pool, cfg: cfg, send: send}
	work := func(want ...string) {
		t.Helper()
		sent = nil
		if err := course.Work(ctx, &river.Job[enroll.AssignmentEmailArgs]{Args: enroll.AssignmentEmailArgs{UserID: 1, CourseID: 2}}); err != nil {
			t.Fatal(err)
		}
		if err := path.Work(ctx, &river.Job[enroll.PathEmailArgs]{Args: enroll.PathEmailArgs{UserID: 1, PathID: 1}}); err != nil {
			t.Fatal(err)
		}
		if len(sent) != len(want) {
			t.Fatalf("%d emails instead of %d: %+v", len(sent), len(want), sent)
		}
		for i, w := range want {
			if !strings.Contains(sent[i].Body, w) {
				t.Errorf("%q is missing in %q", w, sent[i].Body)
			}
		}
	}
	work("Complete these courses first:\n\n- Fire safety\n\nStart here:\n\nhttps://lms.example.com/learn/1\n",
		"Please complete it by 31 January 2027.\n\nCourses to complete:\n\n1. First aid\n2. Fire safety\n\nStart here:\n\nhttps://lms.example.com/\n")
	if _, err := pool.Exec(ctx, "UPDATE enrollments SET completed_at = now() WHERE course_id = 1; DELETE FROM path_enrollments"); err != nil {
		t.Fatal(err)
	}
	work("has been assigned to you.\n\nStart here:\n\nhttps://lms.example.com/learn/2\n")
}

func TestCleanupRemovesUnusedUploads(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (branch_id, email, name, role) VALUES (1, 'an@example.com', 'An', 'admin');
		INSERT INTO files (branch_id, uploaded_by, name, content_type, size, ready, created_at) VALUES
			(1, 1, 'abandoned', '', 1, false, now() - interval '2 days'),
			(1, 1, 'finished', '', 1, true, now() - interval '2 days'),
			(1, 1, 'uploading', '', 1, false, now());
		INSERT INTO courses (branch_id, owner_id, title) VALUES (1, 1, '');
		INSERT INTO submissions (user_id, course_id, lesson_id, submitted_at, body) VALUES (1, 1, 1, now(), '');
		INSERT INTO files (branch_id, uploaded_by, name, content_type, size, ready, created_at, course_id, submission_id) VALUES
			(1, 1, 'forgotten', '', 1, true, now() - interval '2 days', 1, NULL),
			(1, 1, 'handed-in', '', 1, true, now() - interval '2 days', 1, 1),
			(1, 1, 'chosen', '', 1, true, now(), 1, NULL)`); err != nil {
		t.Fatal(err)
	}
	storage, err := files.New(config.Config{StorageDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := (&cleanupWorker{pool: pool, storage: storage}).Work(ctx, nil); err != nil {
		t.Fatal(err)
	}
	var left string
	if err := pool.QueryRow(ctx, "SELECT string_agg(name, ' ' ORDER BY name) FROM files").Scan(&left); err != nil || left != "chosen finished handed-in uploading" {
		t.Errorf("left: %q, %v", left, err)
	}
}

func TestAnnouncementEmail(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (branch_id, email, name, role, locale, disabled_at) VALUES
			(1, 'an@example.com', 'An', 'learner', 'vi', NULL), (1, 'gone@example.com', 'Gone', 'learner', 'en', now());
		INSERT INTO announcements (branch_id, title, body, ends_at) VALUES (1, 'Nghỉ lễ 2/9', 'Kho đóng cửa.', now())`); err != nil {
		t.Fatal(err)
	}
	var sent []Message
	w := &announcementEmailWorker{pool: pool, cfg: config.Config{BaseURL: "https://lms.example.com"}, send: func(_ context.Context, m Message) error {
		sent = append(sent, m)
		return nil
	}}
	for _, args := range []AnnouncementEmailArgs{{1, 1}, {1, 2}, {2, 1}} {
		if err := w.Work(ctx, &river.Job[AnnouncementEmailArgs]{Args: args}); err != nil {
			t.Fatal(err)
		}
	}
	if want := (Message{To: "an@example.com", Subject: "Nghỉ lễ 2/9", Body: "Chào An,\n\nKho đóng cửa.\n\nTất cả thông báo:\n\nhttps://lms.example.com/announcements\n"}); len(sent) != 1 || sent[0] != want {
		t.Errorf("got %+v", sent)
	}
}
