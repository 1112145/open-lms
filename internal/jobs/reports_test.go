package jobs

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/report"
	"github.com/1112145/open-lms/internal/sheet"
	"github.com/1112145/open-lms/internal/testdb"
)

func TestReports(t *testing.T) {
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
		INSERT INTO users (branch_id, email, name, role, locale) VALUES (1, 'bao@example.com', 'Bảo', 'admin', 'vi'),
			(1, 'chi@example.com', 'Chi', 'learner', 'en'), (1, 'dung@example.com', 'Dũng', 'instructor', 'vi'), (1, 'left@example.com', 'Left', 'learner', 'en');
		INSERT INTO courses (branch_id, owner_id, title, published_at, published_title, published_lesson_count)
			VALUES (1, 1, '', now(), 'Safety', 2), (1, 3, '', now(), 'Fire', 1);
		INSERT INTO enrollments (user_id, course_id, assigned_at, due_at, completed_at) VALUES (1, 1, '2027-01-01', NULL, '2027-01-02'),
			(2, 1, '2027-01-01', now() - interval '1 day', NULL), (2, 2, '2027-01-01', NULL, NULL), (4, 1, '2027-01-01', NULL, NULL);
		UPDATE users SET disabled_at = now() WHERE id = 4;
		INSERT INTO reports (branch_id, owner_id, name, content, status, format, every, on_day, next_on, recipient_ids) VALUES
			(1, 1, 'Mọi khóa học', 'progress', '', 'xlsx', 'day', 0, '2030-03-20', '{1,2,4}'),
			(1, 3, 'Weekly', 'progress', 'completed', 'csv', 'week', 1, '2030-03-25', '{2}'),
			(1, 1, 'Monthly', 'certificates', '', 'csv', 'month', 31, '2030-03-31', '{3}'),
			(1, 1, 'By hand', 'progress', '', 'csv', 'never', 0, NULL, '{1}')`)
	cfg := config.Config{BaseURL: "https://lms.example.com", Location: loc}

	// Each step moves to a day and names the emails, as report:person, and the next dates.
	queue := &reportsWorker{pool: pool, cfg: cfg, jobs: client}
	for _, step := range []struct {
		month time.Month
		day   int
		want  string
	}{
		{3, 19, " 20/03 25/03 31/03"},
		{3, 20, "1:1 1:2 1:4 21/03 25/03 31/03"},
		{3, 20, " 21/03 25/03 31/03"},
		// Nothing ran for a week, which is made up for with a single email.
		{3, 28, "1:1 1:2 1:4 2:2 29/03 01/04 31/03"},
		{4, 1, "1:1 1:2 1:4 2:2 3:3 02/04 08/04 30/04"},
	} {
		if err := queue.queue(ctx, time.Date(2030, step.month, step.day, 8, 5, 0, 0, loc)); err != nil {
			t.Fatal(err)
		}
		var emails, dates string
		if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(concat(args->>'report_id', ':', args->>'user_id'), ' ' ORDER BY id), '') FROM river_job
			WHERE queue = 'reports'`).Scan(&emails); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, "SELECT string_agg(to_char(next_on, 'DD/MM'), ' ' ORDER BY id) FROM reports").Scan(&dates); err != nil {
			t.Fatal(err)
		}
		if got := emails + " " + dates; got != step.want {
			t.Errorf("on %d/%d: %q, want %q", step.day, step.month, got, step.want)
		}
		exec("DELETE FROM river_job")
	}
	// Nobody gets reports of someone who may not see them anymore. The dates go on.
	exec("UPDATE users SET role = 'learner' WHERE id = 3; UPDATE users SET disabled_at = now() WHERE id = 1")
	if err := queue.queue(ctx, time.Date(2030, 4, 8, 8, 5, 0, 0, loc)); err != nil {
		t.Fatal(err)
	}
	var jobs, late int
	if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM river_job), (SELECT count(*) FROM reports WHERE next_on <= '2030-04-08')").Scan(&jobs, &late); err != nil {
		t.Fatal(err)
	}
	if jobs != 0 || late != 0 {
		t.Errorf("of owners without rights: %d emails, %d late", jobs, late)
	}

	var sent []Message
	email := &reportEmailWorker{pool: pool, cfg: cfg, send: func(_ context.Context, m Message) error { sent = append(sent, m); return nil }}
	send := func(id, user int64) {
		t.Helper()
		sent = nil
		if err := email.Work(ctx, &river.Job[ReportEmailArgs]{Args: ReportEmailArgs{BranchID: 1, ReportID: id, UserID: user}}); err != nil {
			t.Fatal(err)
		}
	}
	send(1, 2)
	if len(sent) != 0 {
		t.Error("an email was sent for an owner without rights")
	}
	exec("UPDATE users SET role = 'instructor' WHERE id = 3; UPDATE users SET disabled_at = NULL WHERE id = 1")
	for _, c := range [][2]int64{{1, 3}, {1, 4}, {9, 1}} {
		if send(c[0], c[1]); len(sent) != 0 {
			t.Errorf("report %d was sent to person %d", c[0], c[1])
		}
	}

	now := time.Now().In(loc)
	send(1, 1)
	want := "Chào Bảo,\n\nĐây là báo cáo \"Mọi khóa học\" ngày " + now.Format("02/01/2006") + ".\n\nLượt giao khóa học: 3\nĐã hoàn thành: 1\nQuá hạn: 1\n\n" +
		"Danh sách đầy đủ nằm trong tệp đính kèm.\n\nBảo đã tạo báo cáo này và chọn bạn là người nhận.\n"
	if len(sent) != 1 || sent[0].To != "bao@example.com" || sent[0].Subject != "Báo cáo: Mọi khóa học" || sent[0].Body != want {
		t.Fatalf("sent %+v", sent)
	}
	if got := sent[0].File; got == nil || got.Name != "Mọi khóa học "+now.Format(time.DateOnly)+".xlsx" || got.Type != sheet.ContentType("xlsx") {
		t.Fatalf("file: %+v", got)
	}
	rows, err := sheet.Read(sent[0].File.Content, 100)
	if err != nil {
		t.Fatal(err)
	}
	table := ""
	for _, r := range rows {
		table += r[0] + ", " + r[2] + ", " + r[5] + "\n"
	}
	if want := "Họ tên, Khóa học, Trạng thái\nBảo, Safety, Đã hoàn thành\nChi, Safety, Quá hạn\nChi, Fire, Chưa học\n"; table != want {
		t.Errorf("table:\n%s", table)
	}

	// The instructor sees nothing of other people's courses, and nobody has completed Fire.
	send(2, 2)
	if len(sent) != 1 || sent[0].File != nil || !strings.Contains(sent[0].Body, "Nothing matches it today, so there is no file.\n\nDũng set up this report") {
		t.Errorf("empty report: %+v", sent)
	}
}

func TestReportCounts(t *testing.T) {
	totals := report.Totals{Rows: 5, Completed: 2, Overdue: 1, Expired: 3}
	for name, want := range map[string]string{
		"progress ":             "Assigned courses: 5\nCompleted: 2\nOverdue: 1\n\n",
		"progress completed":    "Completed: 5\n\n",
		"progress open":         "Not completed: 5\nOverdue: 1\n\n",
		"progress overdue":      "Overdue: 1\n\n",
		"certificates ":         "Certificates: 5\nExpired: 3\n\n",
		"certificates valid":    "Valid certificates: 5\n\n",
		"certificates expiring": "Certificates: 5\nExpired: 3\n\n",
		"certificates expired":  "Expired certificates: 5\n\n",
	} {
		content, status, _ := strings.Cut(name, " ")
		if got := counts("en", store.Report{Content: content, Status: status}, totals); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestLargeReport(t *testing.T) {
	m := reportEmail(store.ContactRow{Locale: "en"}, store.Report{Name: "All", Content: "progress", Format: "csv"}, "Bảo", report.Totals{Rows: 9}, make([]byte, maxAttachment+1), time.Now())
	if m.File != nil || !strings.Contains(m.Body, "Assigned courses: 9\n") || !strings.Contains(m.Body, "too large for an email. Bảo can download it") {
		t.Errorf("got %+v", m)
	}
}

func TestEncodeFile(t *testing.T) {
	file := bytes.Repeat([]byte{0, 1, 2, 0xff, '\n'}, 1000)
	body := "Chào An,\n\nXem tệp đính kèm.\n"
	b := encode("lms@example.com", Message{To: "an@example.com", Subject: "Báo cáo", Body: body, File: &Attachment{"Tiến độ \"kho\".xlsx", sheet.ContentType("xlsx"), file}}, time.Now())
	for line := range strings.SplitSeq(string(b), "\r\n") {
		if len(line) > 998 || strings.ContainsAny(line, "\r\n") || (len(line) > 76 && !strings.Contains(line, ": ")) {
			t.Fatalf("bad line: %.100q", line)
		}
	}
	m, err := mail.ReadMessage(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	kind, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/mixed" {
		t.Fatalf("%q, %v", kind, err)
	}
	parts := multipart.NewReader(m.Body, params["boundary"])
	var got []string
	for {
		p, err := parts.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, p))
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s|%s|%x", p.Header.Get("Content-Type"), p.FileName(), content))
	}
	want := []string{fmt.Sprintf("text/plain; charset=utf-8||%x", body), fmt.Sprintf("%s|Tiến độ \"kho\".xlsx|%x", sheet.ContentType("xlsx"), file)}
	if !slices.Equal(got, want) {
		a, _ := json.Marshal(got)
		t.Errorf("parts: %.500s", a)
	}
}
