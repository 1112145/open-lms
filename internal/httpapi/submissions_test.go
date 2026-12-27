package httpapi

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/jobs"
)

type taskFixture struct {
	a                      *app
	teacher, an, binh      *client
	anID, id, lesson       int64
	path, draft, my, queue string
}

// newTask publishes a course whose only lesson is an assignment, and gives it to two learners.
func newTask(t *testing.T, settings string) taskFixture {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	f := taskFixture{a: a, anID: a.addUser("an@example.com", auth.Learner).ID}
	binh := a.addUser("binh@example.com", auth.Learner).ID
	f.teacher, f.an, f.binh = a.signIn("teacher@example.com"), a.signIn("an@example.com"), a.signIn("binh@example.com")
	f.path, f.id, _ = f.teacher.newCourse(0)
	f.lesson = f.teacher.addLesson(f.path, parse[courseView](t, f.teacher.want(200, "", "GET", f.path, "")).Chapters[0].ID, "Report", "assignment")
	f.draft, f.queue = f.path+"/lessons/"+str(f.lesson), f.path+"/submissions"
	f.my = fmt.Sprintf("/api/my/courses/%d/lessons/%d", f.id, f.lesson)
	f.save(200, "", "<p>Write a report.</p>", settings)
	f.teacher.want(200, "", "POST", f.path+"/publish", "")
	f.teacher.assign(f.path, str(f.anID)+","+str(binh), "")
	return f
}

func (f taskFixture) save(status int, code, body, settings string) {
	f.a.t.Helper()
	f.teacher.want(status, code, "PUT", f.draft, fmt.Sprintf(`{"title":"Report","body":%q,"url":"","file_id":null,"must_play":false,"assignment":%s}`, body, settings))
}

// work returns what the learner has handed in.
func (f taskFixture) work(c *client) []work {
	f.a.t.Helper()
	return parse[struct{ Assignment myTask }](f.a.t, c.want(200, "", "GET", f.my, "")).Assignment.Work
}

func (f taskFixture) handIn(status int, code string, c *client, text string, files ...string) {
	f.a.t.Helper()
	ids := ""
	if len(files) > 0 {
		ids = `"` + strings.Join(files, `","`) + `"`
	}
	c.want(status, code, "PUT", f.my+"/submission", fmt.Sprintf(`{"text":%q,"file_ids":[%s]}`, text, ids))
}

// grade returns the next work to grade, or 0.
func (f taskFixture) grade(status int, code string, w work, score int, feedback string) int64 {
	f.a.t.Helper()
	at, _ := w.SubmittedAt.MarshalText()
	res := f.teacher.want(status, code, "PUT", f.queue+"/"+str(w.ID)+"/grade", fmt.Sprintf(`{"submitted_at":%q,"score":%d,"feedback":%q}`, at, score, feedback))
	if next := parse[struct{ Next *int64 }](f.a.t, res).Next; next != nil {
		return *next
	}
	return 0
}

// handedIn returns how many courses do not count as overdue, because work waits for a grade.
func (f taskFixture) handedIn() int {
	f.a.t.Helper()
	var n, wrong int
	if err := f.a.pool.QueryRow(f.a.t.Context(), `
		SELECT count(*) FILTER (WHERE handed_in), count(*) FILTER (WHERE handed_in <> EXISTS (
			SELECT FROM submissions s WHERE s.user_id = e.user_id AND s.course_id = e.course_id AND s.waiting
		)) FROM enrollments e`).Scan(&n, &wrong); err != nil {
		f.a.t.Fatal(err)
	}
	if wrong > 0 {
		f.a.t.Errorf("%d enrollments do not match the work", wrong)
	}
	return n
}

// list describes the work in a list.
func (f taskFixture) list(query string) string {
	f.a.t.Helper()
	f.handedIn()
	var out []string
	for _, s := range parse[struct {
		Submissions []struct {
			ID     int64
			Email  string
			Score  *int
			Passed bool
		}
	}](f.a.t, f.teacher.want(200, "", "GET", f.queue+query, "")).Submissions {
		line := str(s.ID) + " " + s.Email
		if s.Score != nil {
			line += fmt.Sprintf(" %d %t", *s.Score, s.Passed)
		}
		out = append(out, line)
	}
	return strings.Join(out, ", ")
}

func TestAssignment(t *testing.T) {
	f := newTask(t, `{"text":true,"files":true,"pass_score":60}`)
	f.a.addUser("other@example.com", auth.Instructor)
	f.a.addUser("admin@example.com", auth.Admin)
	other, admin := f.a.signIn("other@example.com"), f.a.signIn("admin@example.com")

	f.an.want(400, "invalid_input", "POST", f.my+"/complete", "")
	f.handIn(400, "invalid_input", f.an, "  ")
	photo := f.an.uploadTo(f.my+"/files", "file", "image/png", []byte("photo")).ID.String()
	f.handIn(409, "upload_failed", f.binh, "", photo) // Someone else's file.
	f.handIn(204, "", f.an, "First try", photo)
	w := f.work(f.an)
	if len(w) != 1 || w[0].Text != "First try" || len(w[0].Files) != 1 || w[0].Files[0].Size != 5 || w[0].GradedAt != nil || w[0].Score != nil {
		t.Fatalf("handed in: %+v", w)
	}

	// Only the learner and the people who can edit the course may see the file.
	for _, c := range []*client{f.an, f.teacher, admin} {
		if got := c.want(200, "", "GET", "/api/files/"+photo, "").Body.String(); got != "photo" {
			t.Errorf("the file has %q", got)
		}
	}
	for _, c := range []*client{f.binh, other} {
		c.want(404, "not_found", "GET", "/api/files/"+photo, "")
	}
	other.want(404, "not_found", "GET", f.queue, "")
	other.want(404, "not_found", "GET", f.queue+"/"+str(w[0].ID), "")

	// Replacing it before it is graded keeps its place in the list.
	video := f.an.uploadTo(f.my+"/files", "file", "video/mp4", []byte("video")).ID.String()
	f.handIn(204, "", f.an, "Second try", video)
	old := w[0]
	if w = f.work(f.an); len(w) != 1 || w[0].ID != old.ID || w[0].Text != "Second try" || len(w[0].Files) != 1 || w[0].Files[0].ContentType != "video/mp4" {
		t.Fatalf("handed in again: %+v", w)
	}
	f.handIn(204, "", f.binh, "Other")
	others := f.work(f.binh)[0]
	if got := f.list(""); got != fmt.Sprintf("%d an@example.com, %d binh@example.com", old.ID, others.ID) {
		t.Errorf("to grade: %s", got)
	}
	if got := f.list("?q=binh"); got != str(others.ID)+" binh@example.com" {
		t.Errorf("the search found %s", got)
	}
	if b := f.teacher.want(200, "", "GET", "/api/courses", "").Body.String(); !strings.Contains(b, `"waiting":2`) {
		t.Errorf("the list of courses does not say what is waiting: %s", b)
	}

	f.grade(409, "work_changed", old, 90, "")
	if next := f.grade(200, "", w[0], 59, "Please add the numbers."); next != others.ID {
		t.Errorf("the next work is %d", next)
	}
	if w = f.work(f.an); w[0].Passed || *w[0].Score != 59 || w[0].Feedback != "Please add the numbers." || w[0].GradedBy != "Test" {
		t.Errorf("graded: %+v", w[0])
	}
	f.grade(200, "", w[0], 50, "Corrected") // A mistake can be corrected until the learner hands in again.
	f.handIn(204, "", f.an, "Third try")
	f.grade(409, "work_changed", w[0], 70, "")
	if w = f.work(f.an); len(w) != 2 || w[0].Text != "Third try" || w[1].Feedback != "Corrected" {
		t.Fatalf("handed in after grading: %+v", w)
	}
	if v := parse[myCourseView](t, f.an.want(200, "", "GET", "/api/my/courses/"+str(f.id), "")); v.CompletedAt != nil {
		t.Error("the course was completed too early")
	}
	f.grade(200, "", w[0], 60, "")
	if v := parse[myCourseView](t, f.an.want(200, "", "GET", "/api/my/courses/"+str(f.id), "")); v.CompletedAt == nil {
		t.Error("passing the assignment should complete the course")
	}
	// A pass is final.
	f.grade(409, "work_changed", w[0], 10, "")
	f.handIn(409, "work_changed", f.an, "Fourth try")
	f.an.want(409, "work_changed", "POST", f.my+"/files", `{"name":"a","content_type":"image/png","size":1}`)
	if got := f.list("?graded=true"); got != fmt.Sprintf("%d an@example.com 60 true, %d an@example.com 50 false", w[0].ID, old.ID) {
		t.Errorf("graded: %s", got)
	}
	detail := f.teacher.want(200, "", "GET", f.queue+"/"+str(old.ID), "").Body.String()
	for _, part := range []string{"Write a report.", `"pass_score":60`, `"email":"an@example.com"`, "Third try", "Second try"} {
		if !strings.Contains(detail, part) {
			t.Errorf("missing %s in %s", part, detail)
		}
	}
	if n := f.a.jobs("graded_email"); n != 3 {
		t.Errorf("%d emails", n)
	}
	if e := admin.events(); !strings.Contains(strings.Join(e, "\n"), `assignment.graded Report {"score":59,"person":"Test"}`) {
		t.Errorf("logged %q", e)
	}
}

func TestSeveralAssignments(t *testing.T) {
	f := newTask(t, `{"text":true,"files":true,"pass_score":50}`)
	second := f.teacher.addLesson(f.path, 1, "Plan", "assignment")
	draft := f.path + "/lessons/" + str(second)
	f.teacher.want(200, "", "PUT", draft, `{"title":"Plan","body":"<p>x</p>","url":"","file_id":null,"must_play":false,"assignment":{"text":true,"files":true,"pass_score":50}}`)
	f.teacher.want(200, "", "POST", f.path+"/publish", "")
	f.handIn(204, "", f.an, "Report")
	g := f
	g.my = fmt.Sprintf("/api/my/courses/%d/lessons/%d", f.id, second)
	g.handIn(204, "", f.an, "Plan")
	g.handIn(204, "", f.binh, "Plan")
	if n := f.handedIn(); n != 2 {
		t.Errorf("%d people have handed in work", n)
	}
	f.grade(200, "", f.work(f.an)[0], 50, "")
	if n := f.handedIn(); n != 2 {
		t.Errorf("the other work of the first learner still waits, but only %d are left", n)
	}
	// Without the second assignment, nothing waits any more, and the first learner has finished.
	f.teacher.want(204, "", "DELETE", draft, "")
	f.teacher.want(200, "", "POST", f.path+"/publish", "")
	if n := f.handedIn(); n != 0 {
		t.Errorf("%d people still wait", n)
	}
	if v := parse[myCourseView](t, f.an.want(200, "", "GET", "/api/my/courses/"+str(f.id), "")); v.CompletedAt == nil {
		t.Error("the course is not completed")
	}
}

func TestAssignmentSettings(t *testing.T) {
	f := newTask(t, `{"text":true,"files":false,"pass_score":0}`)
	f.save(400, "invalid_input", "x", `{"text":false,"files":false,"pass_score":50}`)
	f.save(400, "invalid_input", "x", `{"text":true,"files":false,"pass_score":101}`)
	f.an.want(409, "work_changed", "POST", f.my+"/files", `{"name":"a","content_type":"image/png","size":1}`)

	// Someone who was still writing when the settings changed is told so.
	f.save(200, "", "<p>x</p>", `{"text":false,"files":true,"pass_score":50}`)
	f.teacher.want(200, "", "POST", f.path+"/publish", "")
	f.handIn(409, "work_changed", f.an, "Text")
	f.an.want(403, "forbidden", "POST", "/api/files", `{"name":"a","content_type":"image/png","size":1}`)
	photo := f.an.uploadTo(f.my+"/files", "file", "image/png", []byte("photo")).ID.String()
	f.handIn(409, "upload_failed", f.an, "", photo, "00000000-0000-0000-0000-000000000000")
	f.handIn(204, "", f.an, "", photo)

	// What a learner has uploaded cannot be shown to everybody.
	file := f.teacher.addLesson(f.path, 1, "File", "file")
	f.teacher.want(404, "not_found", "PUT", f.path+"/lessons/"+str(file), fmt.Sprintf(`{"title":"File","body":"","url":"","file_id":%q,"must_play":false}`, photo))
	for range maxUnused {
		f.an.want(201, "", "POST", f.my+"/files", `{"name":"a","content_type":"image/png","size":1}`)
	}
	f.an.want(429, "too_many_attempts", "POST", f.my+"/files", `{"name":"a","content_type":"image/png","size":1}`)

	// Instructions are needed, and a lesson that is gone needs no grades.
	f.teacher.want(204, "", "DELETE", f.path+"/lessons/"+str(file), "")
	f.save(200, "", "", `{"text":true,"files":true,"pass_score":50}`)
	f.teacher.want(409, "incomplete_lesson", "POST", f.path+"/publish", "")
	f.teacher.want(204, "", "DELETE", f.draft, "")
	f.teacher.addLesson(f.path, 1, "Text", "page")
	f.teacher.want(200, "", "POST", f.path+"/publish", "")
	if got := f.list(""); got != "" {
		t.Errorf("still to grade: %s", got)
	}
	if b := f.an.want(200, "", "GET", "/api/my/courses", "").Body.String(); !strings.Contains(b, `"handed_in":false`) {
		t.Errorf("the learner still waits: %s", b)
	}
}

func TestWaitingForAGradeIsNotOverdue(t *testing.T) {
	f := newTask(t, `{"text":true,"files":true,"pass_score":50}`)
	f.a.addUser("admin@example.com", auth.Admin)
	admin := f.a.signIn("admin@example.com")
	if _, err := f.a.pool.Exec(t.Context(), "UPDATE enrollments SET due_at = now() - interval '1 day'"); err != nil {
		t.Fatal(err)
	}
	overdue := func(want int) {
		t.Helper()
		if b := admin.want(200, "", "GET", "/api/reports/courses", "").Body.String(); !strings.Contains(b, fmt.Sprintf(`"overdue":%d`, want)) {
			t.Errorf("%d should be overdue: %s", want, b)
		}
	}
	overdue(2)
	f.handIn(204, "", f.an, "Done")
	overdue(1)
	if b := f.teacher.want(200, "", "GET", f.path+"/learners", "").Body.String(); strings.Count(b, `"handed_in":true`) != 1 {
		t.Errorf("one learner has handed in work: %s", b)
	}
	if b := admin.want(200, "", "GET", "/api/reports/export?format=csv", "").Body.String(); !strings.Contains(b, "Waiting for a grade") {
		t.Errorf("the report has %s", b)
	}
	f.grade(200, "", f.work(f.an)[0], 10, "")
	overdue(2)

	// Work of people who lost the course is not graded, and comes back with the course.
	f.handIn(204, "", f.an, "Better")
	f.teacher.want(204, "", "DELETE", f.path+"/learners/"+str(f.anID), "")
	if got := f.list(""); got != "" {
		t.Errorf("to grade without the course: %s", got)
	}
	f.teacher.assign(f.path, str(f.anID), "")
	if got := f.list(""); got == "" {
		t.Error("the work is gone")
	}
}

func TestAssignmentStartsAgainWithARenewal(t *testing.T) {
	f := newTask(t, `{"text":true,"files":true,"pass_score":50}`)
	f.handIn(204, "", f.an, "Last year")
	f.grade(200, "", f.work(f.an)[0], 100, "")
	if _, err := f.a.pool.Exec(t.Context(), `
		UPDATE courses SET published_reassign_days = 30;
		INSERT INTO certificate_designs (content) VALUES ('{}');
		INSERT INTO certificates (code, user_id, course_id, design_id, name, title, issued_at, expires_at)
			SELECT 'x', user_id, course_id, 1, '', '', completed_at, now() + interval '1 day' FROM enrollments WHERE completed_at IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	queue, err := jobs.NewClient(f.a.pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := enroll.Run(t.Context(), f.a.pool, queue, time.UTC, func(c *enroll.Changes) error { return c.Renew(t.Context(), f.id) }); err != nil {
		t.Fatal(err)
	}
	if w := f.work(f.an); len(w) != 0 {
		t.Errorf("the learner still sees %+v", w)
	}
	if n := f.handedIn(); n != 0 {
		t.Errorf("%d people wait before handing anything in", n)
	}
	f.handIn(204, "", f.an, "This year")
	w := f.work(f.an)
	if b := f.teacher.want(200, "", "GET", f.queue+"/"+str(w[0].ID), "").Body.String(); !strings.Contains(b, "Last year") {
		t.Errorf("the instructor should see the earlier work: %s", b)
	}
	f.grade(200, "", w[0], 50, "")
	if v := parse[myCourseView](t, f.an.want(200, "", "GET", "/api/my/courses/"+str(f.id), "")); v.CompletedAt == nil {
		t.Error("the course is not completed")
	}
}
