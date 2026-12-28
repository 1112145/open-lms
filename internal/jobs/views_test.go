package jobs

import (
	"archive/tar"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/files"
	"github.com/1112145/open-lms/internal/testdb"
)

func TestViews(t *testing.T) {
	pool := testdb.New(t, nil)
	ctx := t.Context()
	client, err := NewClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	// The converter answers with the status that a file contains. It makes one part of a video for
	// every other word.
	converter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/video" {
			text, _ := io.ReadAll(r.Body)
			status, names, _ := strings.Cut(string(text), " ")
			if status != "200" {
				http.Error(w, "", 422)
				return
			}
			w.Header().Set("Content-Type", "application/x-tar")
			parts := tar.NewWriter(w)
			for _, name := range strings.Fields(names) {
				_ = parts.WriteHeader(&tar.Header{Name: name, Size: 4})
				_, _ = io.WriteString(parts, "part")
			}
			return
		}
		file, _, err := r.FormFile("files")
		if err != nil {
			t.Error(err)
			return
		}
		status := 0
		_, _ = fmt.Fscan(file, &status)
		w.Header().Set("Content-Type", "application/pdf")
		if status == 0 {
			// The connection breaks in the middle of the answer.
			w.Header().Set("Content-Length", "100")
		}
		w.WriteHeader(max(status, 200))
		_, _ = io.WriteString(w, "%PDF")
	}))
	defer converter.Close()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (branch_id, email, name, role) VALUES (1, 'an@example.com', 'An', 'admin');
		INSERT INTO courses (branch_id, owner_id, title) VALUES (1, 1, '');
		INSERT INTO submissions (user_id, course_id, lesson_id, submitted_at, body) VALUES (1, 1, 1, now(), '');
		INSERT INTO files (branch_id, uploaded_by, name, content_type, size, ready, view, course_id, submission_id) VALUES
			(1, 1, 'good.docx', '', 1, true, 'waiting', NULL, NULL), (1, 1, 'damaged.docx', '', 1, true, 'waiting', NULL, NULL),
			(1, 1, 'slow.pptx', '', 1, true, 'waiting', NULL, NULL), (1, 1, 'broken off.pptx', '', 1, true, 'waiting', NULL, NULL),
			(1, 1, 'huge.pptx', '', 300000000, true, 'waiting', NULL, NULL), (1, 1, 'handed in.odt', '', 1, true, 'waiting', 1, 1),
			(1, 1, 'chosen.odt', '', 1, true, 'waiting', 1, NULL), (1, 1, 'uploading.docx', '', 1, false, NULL, NULL, NULL),
			(1, 1, 'picture.png', '', 1, true, NULL, NULL, NULL), (1, 1, 'finished.docx', '', 1, true, 'pdf', NULL, NULL),
			(1, 1, 'good.mp4', 'video/mp4', 300000000, true, 'waiting', NULL, NULL), (1, 1, 'damaged.mov', 'video/mov', 1, true, 'waiting', NULL, NULL),
			(1, 1, 'strange.mkv', 'video/mkv', 1, true, 'waiting', NULL, NULL), (1, 1, 'finished.avi', 'video/avi', 1, true, 'hls', NULL, NULL)`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{StorageDir: t.TempDir(), OfficeURL: converter.URL, VideoURL: converter.URL}
	storage, err := files.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, "SELECT * FROM files")
	if err != nil {
		t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[store.File])
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]store.File{}
	for _, f := range all {
		byName[f.Name] = f
		status := map[string]string{"damaged.docx": "400", "slow.pptx": "503", "broken off.pptx": "0",
			"good.mp4": "200 0.m3u8 0.mp4 cover.jpg master.m3u8", "strange.mkv": "200 ../../secret master.m3u8", "damaged.mov": "422"}[f.Name]
		if status == "" {
			status = "200"
		}
		if err := storage.Put(ctx, f.ID, strings.NewReader(status)); err != nil {
			t.Fatal(err)
		}
	}
	text := func(sql string) (out string) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	queued := `SELECT coalesce(string_agg(names, '; ' ORDER BY queue), '') FROM (
		SELECT queue, queue || ': ' || string_agg(f.name, ', ' ORDER BY f.name) AS names
		FROM river_job j JOIN files f ON f.id = (j.args->>'file_id')::uuid GROUP BY queue)`
	documents, videos := "documents: broken off.pptx, damaged.docx, good.docx, handed in.odt, huge.pptx, slow.pptx", "videos: damaged.mov, good.mp4, strange.mkv"
	for _, step := range []struct{ office, video, want string }{
		{"", "", ""},
		{converter.URL, "", documents},
		{converter.URL, converter.URL, documents + "; " + videos},
		// Nothing is added twice while it waits.
		{converter.URL, converter.URL, documents + "; " + videos},
	} {
		if err := (&viewsWorker{pool: pool, cfg: config.Config{OfficeURL: step.office, VideoURL: step.video}, jobs: client}).Work(ctx, nil); err != nil {
			t.Fatal(err)
		}
		if got := text(queued); got != step.want {
			t.Errorf("with %q and %q: %s", step.office, step.video, got)
		}
	}

	work := func(cfg config.Config, name string, attempt int) string {
		t.Helper()
		id := byName[name].ID
		err := (&viewWorker{pool: pool, cfg: cfg, storage: storage}).Work(ctx, &river.Job[ViewArgs]{
			JobRow: &rivertype.JobRow{Attempt: attempt, MaxAttempts: 5}, Args: ViewArgs{FileID: id}})
		out := text("SELECT coalesce(view, '') FROM files WHERE id = '" + id.String() + "'")
		if err != nil {
			out += ", again"
		}
		if _, err := storage.Size(ctx, files.AsPDF(store.File{ID: id}).ID); err == nil {
			out += ", stored"
		}
		for _, name := range []string{"0.m3u8", "0.mp4", "cover.jpg", "master.m3u8"} {
			part, _ := files.Part(store.File{ID: id}, name)
			if _, err := storage.Size(ctx, part.ID); err == nil {
				out += ", " + name
			}
		}
		return out
	}
	off := cfg
	off.OfficeURL, off.VideoURL = "http://127.0.0.1:1", "http://127.0.0.1:1"
	for _, c := range []struct {
		name    string
		cfg     config.Config
		attempt int
		want    string
	}{
		// Without a converter, even the last attempt decides nothing about the file.
		{"good.docx", off, 5, "waiting, again"},
		{"good.docx", config.Config{}, 1, "waiting"},
		{"good.docx", cfg, 1, "pdf, stored"},
		{"good.docx", cfg, 1, "pdf, stored"},
		{"damaged.docx", cfg, 1, "failed"},
		{"huge.pptx", cfg, 1, "failed"},
		{"slow.pptx", cfg, 4, "waiting, again"},
		{"slow.pptx", cfg, 5, "failed"},
		{"broken off.pptx", cfg, 5, "waiting, again"},
		{"handed in.odt", cfg, 1, "pdf, stored"},
		{"picture.png", cfg, 1, ""},
		{"good.mp4", off, 5, "waiting, again"},
		{"good.mp4", config.Config{OfficeURL: converter.URL}, 1, "waiting"},
		{"good.mp4", cfg, 1, "hls, 0.m3u8, 0.mp4, cover.jpg, master.m3u8"},
		{"damaged.mov", cfg, 1, "failed"},
		{"strange.mkv", cfg, 5, "waiting, again"},
	} {
		if got := work(c.cfg, c.name, c.attempt); got != c.want {
			t.Errorf("%s, attempt %d: %q, want %q", c.name, c.attempt, got, c.want)
		}
	}

	// The PDF goes together with its document.
	if _, err := pool.Exec(ctx, "UPDATE files SET submission_id = NULL, created_at = now() - interval '2 days' WHERE name = 'handed in.odt'"); err != nil {
		t.Fatal(err)
	}
	if err := (&cleanupWorker{pool: pool, storage: storage}).Work(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Size(ctx, files.AsPDF(byName["handed in.odt"]).ID); err == nil {
		t.Error("the PDF of a deleted document is still there")
	}
}
