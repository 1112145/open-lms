package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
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
	if old.View != "" || view(teacher, old.ID) != "" || a.jobs("view") != 0 {
		t.Errorf("without a converter there is nothing to wait for: %+v", old)
	}

	a.cfg.OfficeURL = "http://office:3000"
	a.start(nil)
	if got := view(teacher, old.ID); got != "waiting" {
		t.Errorf("a file from before: %q", got)
	}
	// Browsers do not always know the type, so only the name counts.
	doc := teacher.uploadTo("/api/files", "Nội quy 1.2.DOCX", "application/octet-stream", []byte("x"))
	if doc.View != "waiting" || a.jobs("view") != 1 {
		t.Errorf("uploaded: %+v", doc)
	}
	if sheet := teacher.uploadTo("/api/files", "Giá.xlsx", "", []byte("x")); sheet.View != "" || a.jobs("view") != 1 {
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
	// Lists show an icon for its type.
	draft := parse[courseView](t, teacher.want(200, "", "GET", f.path, "")).Chapters[0].Lessons
	open := parse[myCourseView](t, f.an.want(200, "", "GET", f.my[:strings.Index(f.my, "/lessons/")], "")).Lessons
	if a, b := draft[len(draft)-1].ContentType, open[len(open)-1].ContentType; a != doc.ContentType || b != doc.ContentType || draft[0].ContentType != "" {
		t.Errorf("the lists have %q and %q", a, b)
	}

	// What learners upload waits until they hand it in, and stays private.
	report := f.an.uploadTo(f.my+"/files", "Báo cáo.odt", "", []byte("x"))
	if a.jobs("view") != 1 {
		t.Error("converted before it was handed in")
	}
	for range 2 {
		f.handIn(204, "", f.an, "", report.ID.String())
		if n := a.jobs("view"); n != 2 {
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

func TestVideos(t *testing.T) {
	f := newTask(t, `{"text":false,"files":true,"pass_score":60}`)
	a, teacher := f.a, f.teacher
	old := teacher.uploadTo("/api/files", "Old.mp4", "video/mp4", []byte("x"))
	if old.View != "" || a.jobs("view") != 0 {
		t.Errorf("without a converter there is nothing to wait for: %+v", old)
	}
	a.cfg.VideoURL = "http://video:8080"
	a.start(nil)
	// Browsers do not know every type.
	video := teacher.uploadTo("/api/files", "Bài 1.MKV", "", []byte("original"))
	if video.View != "waiting" || video.ContentType != "video/mkv" || a.jobs("view") != 1 {
		t.Errorf("uploaded: %+v", video)
	}
	if doc := teacher.uploadTo("/api/files", "a.docx", "", []byte("x")); doc.View != "" || a.jobs("view") != 1 {
		t.Errorf("a document has no converter: %+v", doc)
	}
	// What learners hand in stays as it is.
	if work := f.an.uploadTo(f.my+"/files", "a.mp4", "video/mp4", []byte("x")); work.View != "" {
		t.Errorf("handed in: %+v", work)
	}

	path := "/api/files/" + video.ID.String()
	f.an.want(404, "not_found", "GET", path+"/hls/master.m3u8", "")
	for name, text := range map[string]string{"master.m3u8": "#EXTM3U\n0.m3u8", "0.m3u8": "#EXTM3U\n0.mp4", "0.mp4": "0123456789", "cover.jpg": "\xff\xd8"} {
		part, ok := files.Part(store.File{ID: video.ID}, name)
		if err := a.storage.Put(t.Context(), part.ID, strings.NewReader(text)); err != nil || !ok {
			t.Fatal(name, err)
		}
	}
	if err := a.q.SetFileView(t.Context(), store.SetFileViewParams{ID: video.ID, View: files.HLS}); err != nil {
		t.Fatal(err)
	}
	if got := parse[fileInfo](t, f.an.want(200, "", "GET", path+"/info", "")).View; got != "hls" {
		t.Errorf("view %q", got)
	}
	for name, want := range map[string]string{"master.m3u8": "application/vnd.apple.mpegurl", "0.mp4": "video/mp4", "cover.jpg": "image/jpeg"} {
		w := f.an.want(200, "", "GET", path+"/hls/"+name, "")
		if got := w.Header().Get("Content-Type"); got != want || !strings.Contains(w.Header().Get("Cache-Control"), "private") || w.Body.Len() == 0 {
			t.Errorf("%s: %q with %v", name, w.Body, w.Header())
		}
	}
	for _, name := range []string{"source", "a.mp4", "00.mp4", "master.m3u8.mp4", "..%2F0.mp4"} {
		f.an.want(404, "not_found", "GET", path+"/hls/"+name, "")
	}
	f.an.want(404, "not_found", "GET", "/api/files/"+old.ID.String()+"/hls/master.m3u8", "")
	if got := f.an.want(200, "", "GET", path, "").Body.String(); got != "original" {
		t.Errorf("the file itself: %q", got)
	}
}

func TestSubtitles(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	an := a.addUser("an@example.com", auth.Learner)
	teacher, learner := a.signIn("teacher@example.com"), a.signIn("an@example.com")
	srt := "1\r\n00:00:01,000 --> 00:00:02,500\r\nXin chào\r\n"
	vi := teacher.uploadTo("/api/files", "bai-1.vi.srt", "application/x-subrip", []byte(srt))
	en := teacher.uploadTo("/api/files", "bai-1.en.vtt", "", []byte("WEBVTT\n\n00:01.000 --> 00:02.500\nHello\n"))
	video := teacher.uploadTo("/api/files", "bai-1.mp4", "video/mp4", []byte("x"))
	for name, text := range map[string]string{"a.srt": "just text", "b.vtt": "\x89PNG"} {
		f := parse[struct {
			ID     string
			Upload files.Upload
		}](t, teacher.want(201, "", "POST", "/api/files", fmt.Sprintf(`{"name":%q,"content_type":"","size":%d}`, name, len(text))))
		teacher.want(204, "", "PUT", f.Upload.URL, text)
		teacher.want(400, "bad_subtitles", "POST", "/api/files/"+f.ID+"/finish", "")
	}

	course, _, _ := teacher.newCourse(0)
	chapter := parse[courseView](t, teacher.want(200, "", "GET", course, "")).Chapters[0].ID
	lesson := course + "/lessons/" + str(teacher.addLesson(course, chapter, "Video", "file"))
	save := func(status int, code, subtitles string) *httptest.ResponseRecorder {
		t.Helper()
		return teacher.want(status, code, "PUT", lesson, fmt.Sprintf(`{"title":"Video","body":"","url":"","file_id":%q,"must_play":false%s}`, video.ID, subtitles))
	}
	list := func(items ...string) string {
		for i := 0; i < len(items); i += 2 {
			items[i/2] = fmt.Sprintf(`{"language":%q,"file_id":%q}`, items[i], items[i+1])
		}
		return `,"subtitles":[` + strings.Join(items[:len(items)/2], ",") + `]`
	}
	id := func(f fileInfo) string { return f.ID.String() }
	save(400, "invalid_input", list("vi", id(vi), "vi", id(en)))
	save(400, "invalid_input", list("Tiếng Việt", id(vi)))
	save(400, "invalid_input", list("vi", id(video)))
	save(404, "not_found", list("vi", uuid.NewString()))
	type answer struct{ Subtitles []subtitles }
	want := []subtitles{{"vi", vi.ID, "bai-1.vi.srt"}, {"en", en.ID, "bai-1.en.vtt"}}
	for _, w := range []*httptest.ResponseRecorder{save(200, "", list("vi", id(vi), "en", id(en))), save(200, "", "")} {
		if got := parse[answer](t, w).Subtitles; !slices.Equal(got, want) {
			t.Errorf("saved %+v", got)
		}
	}
	teacher.want(200, "", "POST", course+"/publish", "")
	teacher.assign(course, str(an.ID), "")
	if got := parse[answer](t, save(200, "", list())).Subtitles; got == nil || len(got) != 0 {
		t.Errorf("removed: %+v", got)
	}
	// Learners still have what was published.
	if got := parse[answer](t, learner.want(200, "", "GET", "/api/my"+strings.TrimPrefix(lesson, "/api"), "")).Subtitles; !slices.Equal(got, want) {
		t.Errorf("published %+v", got)
	}
	w := learner.want(200, "", "GET", "/api/files/"+id(vi)+"/subtitles", "")
	if got := w.Body.String(); got != "WEBVTT\n\n00:00:01.000 --> 00:00:02.500\nXin chào\n" || w.Header().Get("Content-Type") != "text/vtt; charset=utf-8" {
		t.Errorf("got %q with %v", got, w.Header())
	}
	learner.want(404, "not_found", "GET", "/api/files/"+id(video)+"/subtitles", "")
}
