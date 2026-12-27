package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/google/uuid"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/files"
)

// upload stores a file and returns its id.
func (c *client) upload(kind string, data []byte) string {
	c.a.t.Helper()
	return c.uploadTo("/api/files", "file", kind, data).ID.String()
}

func (c *client) uploadTo(path, name, kind string, data []byte) fileInfo {
	c.a.t.Helper()
	f := parse[struct {
		ID     string
		Upload files.Upload
	}](c.a.t, c.want(201, "", "POST", path, fmt.Sprintf(`{"name":%q,"content_type":%q,"size":%d}`, name, kind, len(data))))
	c.want(204, "", "PUT", f.Upload.URL, string(data))
	return parse[fileInfo](c.a.t, c.want(200, "", "POST", "/api/files/"+f.ID+"/finish", ""))
}

func TestFiles(t *testing.T) {
	a := newApp(t, nil)
	testFiles(t, a, func(u files.Upload, body string) int {
		r := httptest.NewRequest("PUT", "https://lms.example.com"+u.URL, strings.NewReader(body))
		r.AddCookie(a.signIn("teacher@example.com").cookie)
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		return w.Code
	})
	left, err := os.ReadDir(a.cfg.StorageDir)
	if err != nil || len(left) == 0 {
		t.Error("nothing was stored", err)
	}
}

func TestFileInParts(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	c := a.signIn("teacher@example.com")
	f := parse[struct {
		ID     string
		Upload files.Upload
	}](t, c.want(201, "", "POST", "/api/files", `{"name":"a.pdf","content_type":"application/pdf","size":10}`))
	if !f.Upload.Parts {
		t.Fatal("the browser is not told that it may send parts")
	}
	send := func(status int, code string, offset int, part string) {
		t.Helper()
		c.want(status, code, "PUT", fmt.Sprintf("%s?offset=%d", f.Upload.URL, offset), part)
	}
	send(409, "upload_failed", 4, "4567") // The start is missing.
	send(204, "", 0, "0123")
	send(204, "", 4, "45xx") // Cut off by the network, so it is sent again.
	send(204, "", 4, "4567")
	c.want(409, "upload_failed", "POST", "/api/files/"+f.ID+"/finish", "")
	send(409, "upload_failed", 8, "89 and more")
	send(204, "", 8, "89")
	send(400, "invalid_input", 10, "x")
	send(400, "invalid_input", -1, "x")
	c.want(200, "", "POST", "/api/files/"+f.ID+"/finish", "")
	if got := c.want(200, "", "GET", "/api/files/"+f.ID, "").Body.String(); got != "0123456789" {
		t.Errorf("got %q", got)
	}
	send(404, "not_found", 0, "0123456789") // A finished file cannot be replaced.
}

// Runs the same checks against a real S3-compatible service.
func TestFilesS3(t *testing.T) {
	endpoint := os.Getenv("TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("TEST_S3_ENDPOINT is not set")
	}
	a := newApp(t, nil)
	a.cfg.S3 = config.S3{Endpoint: endpoint, Region: "us-east-1", Bucket: "test", AccessKey: "test", SecretKey: "testtest"}
	a.start(nil)
	testFiles(t, a, func(u files.Upload, body string) int {
		r, _ := http.NewRequest("PUT", u.URL, strings.NewReader(body))
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	})
}

func testFiles(t *testing.T, a *app, send func(files.Upload, string) int) {
	a.addUser("teacher@example.com", auth.Instructor)
	a.addUser("an@example.com", auth.Learner)
	teacher, learner := a.signIn("teacher@example.com"), a.signIn("an@example.com")
	type announced struct {
		ID     string
		Upload files.Upload
	}
	announce := func(name, kind string, size int) announced {
		t.Helper()
		return parse[announced](t, teacher.want(201, "", "POST", "/api/files", fmt.Sprintf(`{"name":%q,"content_type":%q,"size":%d}`, name, kind, size)))
	}
	// get follows the redirect to the storage service, if there is one.
	get := func(id, ranges string) *http.Response {
		t.Helper()
		r := httptest.NewRequest("GET", "https://lms.example.com/api/files/"+id, nil)
		r.AddCookie(learner.cookie)
		if ranges != "" {
			r.Header.Set("Range", ranges)
		}
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		if w.Code != 302 {
			return w.Result()
		}
		out, _ := http.NewRequest("GET", w.Header().Get("Location"), nil)
		out.Header = r.Header.Clone()
		out.Header.Del("Cookie")
		res, err := http.DefaultClient.Do(out)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	read := func(res *http.Response) string {
		var b bytes.Buffer
		_, _ = b.ReadFrom(res.Body)
		res.Body.Close()
		return b.String()
	}

	teacher.want(413, "file_too_large", "POST", "/api/files", `{"name":"a","content_type":"video/mp4","size":2000000}`)
	f := announce("Nội quy.pdf", "application/pdf", 10)
	teacher.want(409, "upload_failed", "POST", "/api/files/"+f.ID+"/finish", "")
	if got := get(f.ID, "").StatusCode; got != 404 {
		t.Errorf("an unfinished file: got %d", got)
	}
	if code := send(f.Upload, "0123456789"); code >= 300 {
		t.Fatalf("upload: got %d", code)
	}
	teacher.want(200, "", "POST", "/api/files/"+f.ID+"/finish", "")
	res := get(f.ID, "")
	if body := read(res); body != "0123456789" || res.Header.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "inline") {
		t.Errorf("got %q %v", body, res.Header)
	}
	if res = get(f.ID, "bytes=2-4"); res.StatusCode != 206 || read(res) != "234" {
		t.Errorf("partial request: got %d", res.StatusCode)
	}
	open := func(id uuid.UUID) string {
		t.Helper()
		file, err := a.storage.Open(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		got, err := io.ReadAll(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(got)
	}
	if got := open(uuid.MustParse(f.ID)); got != "0123456789" {
		t.Errorf("the server read %q", got)
	}

	// What the server makes itself is stored completely or not at all.
	made := uuid.New()
	for _, text := range []string{"first", "second"} {
		if err := a.storage.Put(t.Context(), made, strings.NewReader(text)); err != nil || open(made) != text {
			t.Errorf("stored %q instead of %s, %v", open(made), text, err)
		}
	}
	cut := io.MultiReader(strings.NewReader("thi"), iotest.ErrReader(io.ErrUnexpectedEOF))
	if err := a.storage.Put(t.Context(), made, cut); !errors.Is(err, io.ErrUnexpectedEOF) || open(made) != "second" {
		t.Errorf("after a failure: %q, %v", open(made), err)
	}

	page := announce("x.html", "text/html", 9)
	send(page.Upload, "<script/>")
	teacher.want(200, "", "POST", "/api/files/"+page.ID+"/finish", "")
	if res = get(page.ID, ""); res.Header.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("a web page must only be downloadable: %v", res.Header)
	}

	short := announce("short.pdf", "application/pdf", 10)
	send(short.Upload, "012")
	teacher.want(409, "upload_failed", "POST", "/api/files/"+short.ID+"/finish", "")
}

func TestDocuments(t *testing.T) {
	f := newTask(t, `{"text":true,"files":true,"pass_score":60}`)
	a, teacher := f.a, f.teacher
	view := func(c *client, id uuid.UUID) string {
		t.Helper()
		return parse[fileInfo](t, c.want(200, "", "GET", "/api/files/"+id.String()+"/info", "")).View
	}
	old := teacher.uploadTo("/api/files", "Old.doc", "application/msword", []byte("x"))
	if old.View != "" || view(teacher, old.ID) != "" || a.jobs("document") != 0 {
		t.Errorf("without a converter there is nothing to wait for: %+v", old)
	}

	a.cfg.OfficeURL = "http://office:3000"
	a.start(nil)
	if got := view(teacher, old.ID); got != "waiting" {
		t.Errorf("a file from before: %q", got)
	}
	// Browsers do not always know the type, so only the name counts.
	doc := teacher.uploadTo("/api/files", "Nội quy 1.2.DOCX", "application/octet-stream", []byte("x"))
	if doc.View != "waiting" || a.jobs("document") != 1 {
		t.Errorf("uploaded: %+v", doc)
	}
	if sheet := teacher.uploadTo("/api/files", "Giá.xlsx", "", []byte("x")); sheet.View != "" || a.jobs("document") != 1 {
		t.Errorf("a spreadsheet stays a download: %+v", sheet)
	}
	pdf := "/api/files/" + doc.ID.String() + "/pdf"
	teacher.want(404, "not_found", "GET", pdf, "")
	// The worker does this.
	ready := func(id uuid.UUID) {
		t.Helper()
		if err := a.storage.Put(t.Context(), files.AsPDF(store.File{ID: id}).ID, strings.NewReader("%PDF")); err != nil {
			t.Fatal(err)
		}
		if err := a.q.SetFileView(t.Context(), store.SetFileViewParams{ID: id, View: files.PDF}); err != nil {
			t.Fatal(err)
		}
	}
	ready(doc.ID)
	w := f.an.want(200, "", "GET", pdf, "")
	if want := "inline; filename*=utf-8''N%E1%BB%99i%20quy%201.2.pdf"; w.Body.String() != "%PDF" || w.Header().Get("Content-Type") != "application/pdf" || w.Header().Get("Content-Disposition") != want {
		t.Errorf("got %q with %v", w.Body, w.Header())
	}
	if w = f.an.want(200, "", "GET", "/api/files/"+doc.ID.String(), ""); w.Body.String() != "x" {
		t.Errorf("the file itself: %q", w.Body)
	}

	// Lessons say what there is to show, to the author and to learners.
	course := parse[courseView](t, teacher.want(200, "", "GET", f.path, ""))
	lesson := f.path + "/lessons/" + str(teacher.addLesson(f.path, course.Chapters[0].ID, "Rules", "file"))
	saved := teacher.want(200, "", "PUT", lesson, fmt.Sprintf(`{"title":"Rules","body":"","url":"","file_id":%q,"must_play":false}`, doc.ID))
	teacher.want(200, "", "POST", f.path+"/publish", "")
	for _, w := range []*httptest.ResponseRecorder{saved, f.an.want(200, "", "GET", "/api/my"+strings.TrimPrefix(lesson, "/api"), "")} {
		if got := parse[struct{ File fileInfo }](t, w).File; got.ID != doc.ID || got.View != "pdf" {
			t.Errorf("the lesson has %+v", got)
		}
	}

	// What learners upload waits until they hand it in, and stays private.
	report := f.an.uploadTo(f.my+"/files", "Báo cáo.odt", "", []byte("x"))
	if a.jobs("document") != 1 {
		t.Error("converted before it was handed in")
	}
	for range 2 {
		f.handIn(204, "", f.an, "", report.ID.String())
		if n := a.jobs("document"); n != 2 {
			t.Errorf("%d jobs", n)
		}
	}
	ready(report.ID)
	mine := f.work(f.an)[0]
	detail := parse[struct{ Work []work }](t, teacher.want(200, "", "GET", f.queue+"/"+str(mine.ID), "")).Work
	if mine.Files[0].View != "pdf" || detail[0].Files[0].View != "pdf" {
		t.Errorf("handed in: %+v, %+v", mine, detail)
	}
	teacher.want(200, "", "GET", "/api/files/"+report.ID.String()+"/pdf", "")
	for _, path := range []string{"", "/info", "/pdf"} {
		f.binh.want(404, "not_found", "GET", "/api/files/"+report.ID.String()+path, "")
	}
}
