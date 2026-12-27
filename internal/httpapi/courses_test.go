package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/files"
)

func parse[T any](t testing.TB, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	return v
}

type created struct{ ID int64 }

type courseView struct {
	Changed  bool
	Category string
	Chapters []chapterItem
}

type myCourseView struct {
	LastLessonID *int64     `json:"last_lesson_id"`
	CompletedAt  *time.Time `json:"completed_at"`
	Lessons      []myLesson
}

// newCourse creates a course with one chapter and the given number of text lessons.
func (c *client) newCourse(lessons int) (path string, id int64, lessonIDs []int64) {
	t := c.a.t
	t.Helper()
	id = parse[created](t, c.want(201, "", "POST", "/api/courses", `{"title":"An toàn lao động"}`)).ID
	path = fmt.Sprintf("/api/courses/%d", id)
	v := parse[courseView](t, c.want(200, "", "PUT", path+"/outline", `{"chapters":[{"id":null,"title":"One","lessons":[]}]}`))
	for i := range lessons {
		lessonIDs = append(lessonIDs, c.addLesson(path, v.Chapters[0].ID, fmt.Sprintf("Lesson %d", i+1), "page"))
	}
	return path, id, lessonIDs
}

func (c *client) addLesson(course string, chapter int64, title, kind string) int64 {
	c.a.t.Helper()
	return parse[created](c.a.t, c.want(201, "", "POST", course+"/lessons", fmt.Sprintf(`{"chapter_id":%d,"title":%q,"kind":%q}`, chapter, title, kind))).ID
}

func (c *client) assign(course string, users, groups string) {
	c.a.t.Helper()
	c.want(204, "", "POST", course+"/learners", `{"user_ids":[`+users+`],"group_ids":[`+groups+`]}`)
}

func str(id int64) string { return fmt.Sprint(id) }

func TestLearnACourse(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	an := a.addUser("an@example.com", auth.Learner)
	teacher, learner := a.signIn("teacher@example.com"), a.signIn("an@example.com")
	path, id, lessons := teacher.newCourse(2)
	my := "/api/my" + strings.TrimPrefix(path, "/api")
	lesson := func(i int) string { return my + "/lessons/" + str(lessons[i]) }

	teacher.want(409, "course_not_published", "POST", path+"/learners", `{"user_ids":[`+str(an.ID)+`],"group_ids":[]}`)
	teacher.want(204, "", "PUT", path, `{"title":"Safety","description":"D","category":"Compliance","ordered":true}`)
	teacher.want(200, "", "PUT", path+"/lessons/"+str(lessons[0]), `{"title":"Intro","body":"<p>Hi</p><script>x()</script>","url":"","file_id":null,"must_play":false}`)
	if v := parse[courseView](t, teacher.want(200, "", "POST", path+"/publish", "")); v.Changed || v.Category != "Compliance" {
		t.Errorf("after publishing: %+v", v)
	}
	learner.want(404, "not_found", "GET", my, "")
	teacher.assign(path, str(an.ID), "")
	teacher.assign(path, str(an.ID), "") // Assigning again must not send a second email.
	var emails int
	if err := a.pool.QueryRow(t.Context(), "SELECT count(*) FROM river_job WHERE kind = 'assignment_email'").Scan(&emails); err != nil || emails != 1 {
		t.Errorf("emails: %d, %v", emails, err)
	}

	if b := learner.want(200, "", "GET", lesson(0), "").Body.String(); strings.Contains(b, "script") || !strings.Contains(b, "Hi") {
		t.Errorf("unexpected lesson: %s", b)
	}
	learner.want(403, "lesson_locked", "GET", lesson(1), "")
	learner.want(403, "lesson_locked", "POST", lesson(1)+"/complete", "")
	v := parse[myCourseView](t, learner.want(200, "", "POST", lesson(0)+"/complete", ""))
	if !v.Lessons[0].Done || v.Lessons[1].Locked || v.CompletedAt != nil || *v.LastLessonID != lessons[0] {
		t.Errorf("after the first lesson: %+v", v)
	}
	learner.want(200, "", "POST", lesson(0)+"/complete", "") // Twice must count once.
	if v = parse[myCourseView](t, learner.want(200, "", "POST", lesson(1)+"/complete", "")); v.CompletedAt == nil {
		t.Error("the course should be complete")
	}
	list := func() string { return learner.want(200, "", "GET", "/api/my/courses", "").Body.String() }
	if b := list(); !strings.Contains(b, `"lessons_done":2`) || !strings.Contains(b, `"lesson_count":2`) {
		t.Error(b)
	}

	// Changes stay hidden until they are published, and then the finished course stays finished.
	chapter := parse[courseView](t, teacher.want(200, "", "GET", path, "")).Chapters[0].ID
	teacher.addLesson(path, chapter, "New", "page")
	teacher.want(204, "", "DELETE", path+"/lessons/"+str(lessons[1]), "")
	teacher.want(204, "", "PUT", path, `{"title":"New title","description":"New text","category":"New category","ordered":true}`)
	if v = parse[myCourseView](t, learner.want(200, "", "GET", my, "")); len(v.Lessons) != 2 || v.Lessons[1].Title != "Lesson 2" {
		t.Errorf("the draft is visible to learners: %+v", v)
	}
	if b := list(); strings.Contains(b, "New") || !strings.Contains(b, `"category":"Compliance"`) {
		t.Errorf("the draft is visible to learners: %s", b)
	}
	teacher.want(200, "", "POST", path+"/publish", "")
	if b := list(); !strings.Contains(b, `"title":"New title"`) || !strings.Contains(b, `"category":"New category"`) {
		t.Errorf("after publishing again: %s", b)
	}
	v = parse[myCourseView](t, learner.want(200, "", "GET", my, ""))
	if len(v.Lessons) != 2 || v.Lessons[1].Title != "New" || v.Lessons[1].Done || v.CompletedAt == nil {
		t.Errorf("after publishing again: %+v", v)
	}
	if b := teacher.want(200, "", "GET", path+"/learners", "").Body.String(); !strings.Contains(b, `"lessons_done":1`) {
		t.Errorf("progress was not counted again: %s", b)
	}

	// Progress survives when the course is taken away and assigned again.
	teacher.want(204, "", "DELETE", path+"/learners/"+str(an.ID), "")
	learner.want(404, "not_found", "GET", lesson(0), "")
	teacher.assign(path, str(an.ID), "")
	if v = parse[myCourseView](t, learner.want(200, "", "GET", my, "")); !v.Lessons[0].Done {
		t.Error("progress was lost")
	}
	teacher.want(409, "course_published", "DELETE", path, "")
	_ = id
}

func TestLessonsCompletedAtOnceAreAllCounted(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	an := a.addUser("an@example.com", auth.Learner)
	teacher, learner := a.signIn("teacher@example.com"), a.signIn("an@example.com")
	path, _, lessons := teacher.newCourse(8)
	teacher.want(200, "", "POST", path+"/publish", "")
	teacher.assign(path, str(an.ID), "")
	var wg sync.WaitGroup
	for _, l := range lessons {
		wg.Go(func() {
			c := &client{a, learner.cookie}
			if w := c.do("POST", "/api/my"+strings.TrimPrefix(path, "/api")+"/lessons/"+str(l)+"/complete", ""); w.Code != 200 {
				t.Errorf("got %d %s", w.Code, w.Body)
			}
		})
	}
	wg.Go(func() {
		c := &client{a, teacher.cookie}
		if w := c.do("POST", path+"/publish", ""); w.Code != 200 {
			t.Errorf("publish: got %d %s", w.Code, w.Body)
		}
	})
	wg.Wait()
	if b := teacher.want(200, "", "GET", path+"/learners", "").Body.String(); !strings.Contains(b, `"lessons_done":8`) || strings.Contains(b, `"completed_at":null`) {
		t.Error(b)
	}
}

func TestOutline(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	c := a.signIn("teacher@example.com")
	path, _, l := c.newCourse(3)
	first := parse[courseView](t, c.want(200, "", "GET", path, "")).Chapters[0].ID
	save := func(status int, code, body string) *httptest.ResponseRecorder {
		t.Helper()
		return c.want(status, code, "PUT", path+"/outline", body)
	}
	v := parse[courseView](t, save(200, "", fmt.Sprintf(`{"chapters":[{"id":null,"title":"New","lessons":[%d]},{"id":%d,"title":"Old","lessons":[%d,%d]}]}`, l[2], first, l[1], l[0])))
	if len(v.Chapters) != 2 || v.Chapters[0].Lessons[0].ID != l[2] || v.Chapters[1].Lessons[0].ID != l[1] || v.Chapters[1].Title != "Old" {
		t.Errorf("unexpected outline: %+v", v)
	}
	save(409, "outline_changed", fmt.Sprintf(`{"chapters":[{"id":%d,"title":"X","lessons":[%d]}]}`, first, l[0]))
	save(409, "outline_changed", fmt.Sprintf(`{"chapters":[{"id":999,"title":"X","lessons":[%d,%d,%d]}]}`, l[0], l[1], l[2]))
	save(400, "invalid_input", `{"chapters":[{"id":null,"title":"","lessons":[]}]}`)
	v = parse[courseView](t, save(200, "", fmt.Sprintf(`{"chapters":[{"id":%d,"title":"Old","lessons":[%d,%d,%d]}]}`, first, l[0], l[1], l[2])))
	if len(v.Chapters) != 1 || len(v.Chapters[0].Lessons) != 3 {
		t.Errorf("chapter was not removed: %+v", v)
	}
}

func TestPublishingNeedsCompleteLessons(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	c := a.signIn("teacher@example.com")
	path, _, _ := c.newCourse(0)
	c.want(409, "no_lessons", "POST", path+"/publish", "")
	chapter := parse[courseView](t, c.want(200, "", "GET", path, "")).Chapters[0].ID
	embed := path + "/lessons/" + str(c.addLesson(path, chapter, "Video", "embed"))
	c.want(409, "incomplete_lesson", "POST", path+"/publish", "")
	c.want(400, "bad_url", "PUT", embed, `{"title":"Video","url":"http://example.com"}`)
	c.want(400, "bad_url", "PUT", embed, `{"title":"Video","url":"https://lms.example.com/users"}`)
	c.want(200, "", "PUT", embed, `{"title":"Video","url":"https://youtu.be/dQw4w9WgXcQ"}`)
	c.want(200, "", "POST", path+"/publish", "")
}

func TestInstructorsEditOnlyTheirCourses(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("one@example.com", auth.Instructor)
	a.addUser("two@example.com", auth.Instructor)
	a.addUser("admin@example.com", auth.Admin)
	one, two, admin := a.signIn("one@example.com"), a.signIn("two@example.com"), a.signIn("admin@example.com")
	path, _, lessons := one.newCourse(1)
	for _, call := range [][2]string{{"GET", path}, {"PUT", path}, {"DELETE", path}, {"PUT", path + "/outline"}, {"POST", path + "/publish"},
		{"POST", path + "/lessons"}, {"GET", path + "/lessons/" + str(lessons[0])}, {"PUT", path + "/lessons/" + str(lessons[0])},
		{"DELETE", path + "/lessons/" + str(lessons[0])}, {"GET", path + "/learners"}, {"POST", path + "/learners"}, {"DELETE", path + "/learners/1"}} {
		two.want(404, "not_found", call[0], call[1], "{}")
	}
	if b := two.want(200, "", "GET", "/api/courses", "").Body.String(); strings.Contains(b, "An toàn") {
		t.Error("the list shows someone else's course")
	}
	admin.want(200, "", "GET", path, "")
	// A lesson can only be reached through its own course.
	other, _, _ := two.newCourse(0)
	two.want(404, "not_found", "GET", other+"/lessons/"+str(lessons[0]), "")
}

func TestSearchIgnoresDiacritics(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	c := a.signIn("admin@example.com")
	c.newCourse(0)
	for q, want := range map[string]bool{"an%20toan": true, "LAO%20DONG": true, "an%20to%C3%A0n": true, "%25": false, "_": false, "xyz": false} {
		if got := strings.Contains(c.want(200, "", "GET", "/api/courses?q="+q, "").Body.String(), "An toàn"); got != want {
			t.Errorf("%s: found = %v", q, got)
		}
	}
	c.want(201, "", "POST", "/api/users", `{"email":"dung@example.com","name":"Đỗ Dũng","role":"learner","locale":"vi"}`)
	if b := c.want(200, "", "GET", "/api/users?q=do+dung", "").Body.String(); !strings.Contains(b, "dung@example.com") {
		t.Error(b)
	}
}

func TestGroups(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	an, binh := a.addUser("an@example.com", auth.Learner), a.addUser("binh@example.com", auth.Learner)
	c := a.signIn("admin@example.com")
	g := parse[created](t, c.want(201, "", "POST", "/api/groups", `{"name":"Kho"}`)).ID
	c.want(409, "name_taken", "POST", "/api/groups", `{"name":"Kho"}`)
	path := "/api/groups/" + str(g)
	c.want(400, "invalid_input", "POST", path+"/members", `{"user_ids":[9999]}`)
	c.want(204, "", "POST", path+"/members", `{"user_ids":[`+str(an.ID)+`]}`)

	course, id, _ := c.newCourse(1)
	c.want(200, "", "POST", course+"/publish", "")
	c.want(400, "invalid_input", "POST", course+"/learners", `{"user_ids":[],"group_ids":[`+str(g)+`],"due_at":"2020-01-01T00:00:00Z"}`)
	c.want(204, "", "POST", course+"/learners", `{"user_ids":[],"group_ids":[`+str(g)+`],"due_at":"2099-01-01T00:00:00Z"}`)
	c.want(204, "", "POST", path+"/members", `{"user_ids":[`+str(binh.ID)+`]}`)
	learners := func() string { return c.want(200, "", "GET", course+"/learners", "").Body.String() }
	if b := learners(); !strings.Contains(b, "an@") || !strings.Contains(b, "binh@") || strings.Count(b, "2099-01-01") != 2 {
		t.Errorf("group members did not get the course: %s", b)
	}
	c.want(204, "", "DELETE", path+"/members/"+str(binh.ID), "")
	c.want(204, "", "DELETE", path+"/courses/"+str(id), "")
	c.want(404, "not_found", "DELETE", path+"/courses/"+str(id), "")
	c.want(204, "", "DELETE", path, "")
	if b := learners(); !strings.Contains(b, "binh@") {
		t.Error("leaving a group should not remove courses")
	}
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
	storage, err := files.New(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if a.handler, err = New(a.cfg, a.pool, nil, storage, nil); err != nil {
		t.Fatal(err)
	}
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
	storage, err := files.New(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	file, err := storage.Open(t.Context(), uuid.MustParse(f.ID))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if got, err := io.ReadAll(file); err != nil || string(got) != "0123456789" {
		t.Errorf("the server read %q, %v", got, err)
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

func TestLearningSpeed(t *testing.T) {
	if os.Getenv("SPEED_TEST") == "" {
		t.Skip("SPEED_TEST is not set")
	}
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	// 10,000 learners with 20 of 100 courses each, half of 20 lessons done: 2 million progress rows.
	// Every fourth course is overdue, and for a tenth of those, work waits for a grade.
	if _, err := a.pool.Exec(t.Context(), `
		INSERT INTO users (branch_id, email, name, role) SELECT 1, 'user' || i || '@example.com', 'User ' || i, 'learner' FROM generate_series(1, 9999) i;
		INSERT INTO courses (branch_id, owner_id, title, published_at, published_title, published_lesson_count)
			SELECT 1, 1, 'Course ' || i, now(), 'Course ' || i, 20 FROM generate_series(1, 100) i;
		INSERT INTO published_lessons (course_id, lesson_id, position, chapter_title, title, kind, body, url, must_play)
			SELECT c, c * 100 + l, l, 'Chapter', 'Lesson ' || l, 'page', '', '', false FROM generate_series(1, 100) c, generate_series(1, 20) l;
		INSERT INTO enrollments (user_id, course_id, lessons_done, due_at, handed_in)
			SELECT u, (u * 7 + k * 5) % 100 + 1, 10, CASE WHEN k % 4 = 0 THEN now() - interval '1 day' END, k % 4 = 0 AND u % 10 = 0
			FROM generate_series(1, 10000) u, generate_series(0, 19) k;
		INSERT INTO submissions (user_id, course_id, lesson_id, submitted_at, body)
			SELECT user_id, course_id, course_id * 100 + 11, now(), '' FROM enrollments WHERE handed_in;
		INSERT INTO groups (branch_id, name) SELECT 1, 'Group ' || i FROM generate_series(1, 50) i;
		INSERT INTO group_members (group_id, user_id) SELECT u % 50 + 1, u FROM generate_series(1, 10000) u;
		INSERT INTO lesson_progress (user_id, course_id, lesson_id)
			SELECT user_id, course_id, course_id * 100 + l FROM enrollments, generate_series(1, 10) l;
		`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(t.Context(), "VACUUM ANALYZE"); err != nil {
		t.Fatal(err)
	}
	c := a.signIn("admin@example.com")
	mine := parse[struct{ Courses []created }](t, c.want(200, "", "GET", "/api/my/courses", "")).Courses
	first := fmt.Sprintf("/api/my/courses/%d", mine[0].ID)
	for _, call := range []struct{ method, path string }{
		{"GET", "/api/my/courses"},
		{"GET", first},
		{"GET", first + "/lessons/" + str(mine[0].ID*100+3)},
		{"POST", first + "/lessons/" + str(mine[0].ID*100+15) + "/complete"},
		{"GET", fmt.Sprintf("/api/courses/%d/learners", mine[0].ID)},
		{"GET", fmt.Sprintf("/api/courses/%d/submissions", mine[0].ID)},
		{"GET", "/api/courses"},
		{"GET", "/api/users?q=user+49"},
		{"GET", "/api/reports/courses"},
		{"GET", "/api/reports/people"},
		{"GET", "/api/reports/groups"},
	} {
		times := make([]time.Duration, 200)
		for i := range times {
			start := time.Now()
			c.want(200, "", call.method, call.path, "")
			times[i] = time.Since(start)
		}
		slices.Sort(times)
		p95 := times[len(times)*95/100]
		t.Logf("%s %s: median %s, p95 %s", call.method, call.path, times[len(times)/2], p95)
		if p95 > 50*time.Millisecond {
			t.Errorf("%s: p95 is %s, the target is 50ms", call.path, p95)
		}
	}
	start := time.Now()
	size := c.want(200, "", "GET", "/api/reports/export?format=xlsx", "").Body.Len()
	t.Logf("exporting 200,000 rows: %s, %d KB", time.Since(start), size/1024)
}
