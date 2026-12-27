package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/files"
	"github.com/1112145/open-lms/internal/sheet"
)

type attemptResult struct {
	ID          int64
	Score       *int
	Passed      bool
	SecondsLeft *int       `json:"seconds_left"`
	SubmittedAt *time.Time `json:"submitted_at"`
	Questions   []struct{ Prompt string }
	Answers     []struct{ Choices []int }
	Review      []struct{ Solution []string }
}

type quizFixture struct {
	a                *app
	teacher, learner *client
	path, my         string
	lesson, user     int64
	questions        []int64
}

// newQuiz publishes a course with one quiz of two questions, whose answers are "true".
func newQuiz(t *testing.T, settings string) quizFixture {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	an := a.addUser("an@example.com", auth.Learner)
	f := quizFixture{a: a, teacher: a.signIn("teacher@example.com"), learner: a.signIn("an@example.com"), user: an.ID}
	f.path, _, _ = f.teacher.newCourse(0)
	chapter := parse[courseView](t, f.teacher.want(200, "", "GET", f.path, "")).Chapters[0].ID
	f.lesson = f.teacher.addLesson(f.path, chapter, "Quiz", "quiz")
	f.teacher.want(409, "", "POST", f.path+"/publish", "")
	for i := range 2 {
		f.questions = append(f.questions, parse[created](t, f.teacher.want(201, "", "POST", f.path+"/questions",
			fmt.Sprintf(`{"type":"true_false","prompt":"Q%d","correct":[0]}`, i))).ID)
	}
	f.saveQuiz(settings)
	f.teacher.want(200, "", "POST", f.path+"/publish", "")
	f.teacher.assign(f.path, str(an.ID), "")
	f.my = "/api/my" + strings.TrimPrefix(f.path, "/api") + "/lessons/" + str(f.lesson)
	return f
}

func (f quizFixture) saveQuiz(settings string) {
	f.teacher.want(200, "", "PUT", f.path+"/lessons/"+str(f.lesson), fmt.Sprintf(
		`{"title":"Quiz","body":"","url":"","file_id":null,"must_play":false,"quiz":{"question_ids":[%d,%d],"pass_score":100,%s}}`, f.questions[0], f.questions[1], settings))
}

func (f quizFixture) start() attemptResult {
	return parse[attemptResult](f.a.t, f.learner.want(201, "", "POST", f.my+"/attempts", ""))
}

const (
	rightAnswers = `{"answers":[{"choices":[0]},{"choices":[0]}]}`
	halfRight    = `{"answers":[{"choices":[0]},{"choices":[1]}]}`
)

func TestQuiz(t *testing.T) {
	f := newQuiz(t, `"max_attempts":2,"show_answers":true`)
	f.learner.want(409, "quiz_not_passed", "POST", f.my+"/complete", "")
	w := f.learner.want(201, "", "POST", f.my+"/attempts", "")
	if strings.Contains(w.Body.String(), "correct") {
		t.Errorf("the answers were sent: %s", w.Body)
	}
	first := parse[attemptResult](t, w)
	attempt := "/api/my/attempts/" + str(first.ID)
	f.learner.want(204, "", "PUT", attempt, halfRight)
	again := parse[attemptResult](t, f.learner.want(200, "", "POST", f.my+"/attempts", ""))
	if again.ID != first.ID || len(again.Answers) != 2 || again.Review != nil {
		t.Errorf("the attempt did not continue: %+v", again)
	}
	f.teacher.want(404, "not_found", "GET", attempt, "")
	f.learner.want(400, "invalid_input", "POST", attempt+"/submit", `{}`)
	r := parse[attemptResult](t, f.learner.want(200, "", "POST", attempt+"/submit", halfRight))
	if *r.Score != 50 || r.Passed || len(r.Review) != 2 || r.Review[1].Solution[0] != "true" {
		t.Errorf("first result: %+v", r)
	}
	// Submitting again must not change the result.
	if r = parse[attemptResult](t, f.learner.want(200, "", "POST", attempt+"/submit", rightAnswers)); *r.Score != 50 {
		t.Errorf("the result changed to %d", *r.Score)
	}
	f.learner.want(409, "attempt_over", "PUT", attempt, rightAnswers)

	second := f.start()
	f.learner.want(200, "", "POST", "/api/my/attempts/"+str(second.ID)+"/submit", halfRight)
	f.learner.want(409, "no_attempts_left", "POST", f.my+"/attempts", "")
	learner := f.path + "/learners/" + str(f.user)
	f.teacher.want(204, "", "POST", learner+"/forgive", "")
	f.teacher.want(404, "not_found", "POST", learner+"/forgive", "")
	third := f.start()
	f.learner.want(200, "", "POST", "/api/my/attempts/"+str(third.ID)+"/submit", rightAnswers)
	if b := f.teacher.want(200, "", "GET", learner+"/attempts", "").Body.String(); strings.Count(b, `"forgiven":true`) != 2 {
		t.Error(b)
	}
	my := strings.TrimSuffix(f.my, "/lessons/"+str(f.lesson))
	if v := parse[myCourseView](t, f.learner.want(200, "", "GET", my, "")); v.CompletedAt == nil {
		t.Error("passing the quiz should complete the course")
	}
	var logged int
	if err := f.a.pool.QueryRow(t.Context(), "SELECT count(*) FROM events WHERE action = 'course.completed'").Scan(&logged); err != nil || logged != 1 {
		t.Errorf("completion was logged %d times, %v", logged, err)
	}
}

func TestQuizTimeLimit(t *testing.T) {
	f := newQuiz(t, `"time_limit":10`)
	a := f.start()
	if a.SecondsLeft == nil || *a.SecondsLeft < 590 {
		t.Fatalf("seconds left: %v", a.SecondsLeft)
	}
	attempt := "/api/my/attempts/" + str(a.ID)
	f.learner.want(204, "", "PUT", attempt, halfRight)
	pass := func(d string) {
		if _, err := f.a.pool.Exec(t.Context(), "UPDATE quiz_attempts SET deadline = now() - $1::interval WHERE submitted_at IS NULL", d); err != nil {
			t.Fatal(err)
		}
	}
	pass("1 minute")
	f.learner.want(409, "attempt_over", "PUT", attempt, rightAnswers)
	if r := parse[attemptResult](t, f.learner.want(200, "", "POST", attempt+"/submit", rightAnswers)); *r.Score != 50 {
		t.Errorf("late answers were counted: %d", *r.Score)
	}
	// A submission on the last second still counts.
	a = f.start()
	pass("2 seconds")
	if r := parse[attemptResult](t, f.learner.want(200, "", "POST", "/api/my/attempts/"+str(a.ID)+"/submit", rightAnswers)); !r.Passed {
		t.Error("answers sent in time were not counted")
	}
	// An abandoned attempt is closed when the learner comes back.
	a = f.start()
	pass("1 minute")
	if b := f.start(); b.ID == a.ID {
		t.Error("an expired attempt continued")
	}
}

func TestQuizStartedTwiceAtOnce(t *testing.T) {
	f := newQuiz(t, `"max_attempts":1`)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			c := &client{f.a, f.learner.cookie}
			if w := c.do("POST", f.my+"/attempts", ""); w.Code != 200 && w.Code != 201 {
				t.Errorf("got %d %s", w.Code, w.Body)
			}
		})
	}
	wg.Wait()
}

func TestQuestionBank(t *testing.T) {
	f := newQuiz(t, `"draw":1`)
	f.a.addUser("other@example.com", auth.Instructor)
	f.a.signIn("other@example.com").want(404, "not_found", "GET", f.path+"/questions", "")
	question := f.path + "/questions/" + str(f.questions[0])
	f.teacher.want(400, "question_count", "POST", f.path+"/questions", `{"type":"single","prompt":"Q","options":["one"],"correct":[0]}`)
	f.teacher.want(409, "question_in_use", "DELETE", question, "")
	// A changed question reaches learners only after publishing.
	for _, q := range f.questions {
		f.teacher.want(204, "", "PUT", f.path+"/questions/"+str(q), `{"type":"true_false","prompt":"New","correct":[1]}`)
	}
	if v := parse[courseView](t, f.teacher.want(200, "", "GET", f.path, "")); !v.Changed {
		t.Error("the course should have unpublished changes")
	}
	if a := f.start(); len(a.Questions) != 1 || a.Questions[0].Prompt == "New" {
		t.Errorf("unexpected questions: %+v", a.Questions)
	}
	other, _, _ := f.teacher.newCourse(0)
	f.teacher.want(404, "not_found", "PUT", other+"/questions/"+str(f.questions[0]), `{"type":"true_false","prompt":"X","correct":[1]}`)
}

func TestImportUsers(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	a.addUser("known@example.com", auth.Learner)
	admin := a.signIn("admin@example.com")
	path, _, _ := admin.newCourse(1)
	admin.want(200, "", "POST", path+"/publish", "")
	sales := parse[created](t, admin.want(201, "", "POST", "/api/groups", `{"name":"Sales"}`)).ID
	admin.assign(path, "", str(sales))

	type result struct {
		New, Existing int
		Saved         bool
		Problems      []importProblem
	}
	send := func(query, body string) result {
		t.Helper()
		return parse[result](t, admin.want(200, "", "POST", "/api/users/import"+query, body))
	}
	bad := "Họ tên;Email;Vai trò\n;x@example.com;\nAn;nonsense;boss\nBa;ba@example.com;\nBa;BA@example.com;"
	if r := send("", bad); r.Saved || len(r.Problems) != 4 || r.Problems[0].Row != 2 {
		t.Errorf("a bad file: %+v", r)
	}
	good := "Name,Email,Role,Language,Groups\nĐỗ An,an@example.com,Giảng viên,vi,Sales; New team\nKnown,known@example.com,,,\n\nBình,binh@example.com,,,Sales\n"
	if r := send("?preview=1", good); r.Saved || r.New != 2 || r.Existing != 1 {
		t.Errorf("preview: %+v", r)
	}
	if r := send("", good); !r.Saved || r.New != 2 {
		t.Errorf("import: %+v", r)
	}
	if r := send("", good); r.New != 0 || r.Existing != 3 {
		t.Errorf("second import: %+v", r)
	}
	var courses, invitations int
	if err := a.pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM enrollments), (SELECT count(*) FROM river_job WHERE kind = 'password_email')").Scan(&courses, &invitations); err != nil || courses != 2 || invitations != 2 {
		t.Errorf("%d courses and %d invitations, %v", courses, invitations, err)
	}
	admin.want(400, "bad_file", "POST", "/api/users/import", "hello")
	admin.want(413, "", "POST", "/api/users/import", strings.Repeat("x", 11<<20))
	for _, format := range []string{"csv", "xlsx"} {
		b := admin.want(200, "", "GET", "/api/users/export?format="+format, "").Body.Bytes()
		rows, err := sheet.Read(b, 100)
		if err != nil || len(rows) != 5 || rows[3][0] != "Đỗ An" || rows[3][4] != "New team; Sales" {
			t.Errorf("export: %q, %v", rows, err)
		}
		if r := send("", string(b)); r.Existing != 4 || len(r.Problems) != 0 {
			t.Errorf("an exported file could not be imported: %+v", r)
		}
	}
}

func TestReports(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	a.addUser("teacher@example.com", auth.Instructor)
	a.addUser("other@example.com", auth.Instructor)
	an := a.addUser("an@example.com", auth.Learner)
	admin, teacher, learner := a.signIn("admin@example.com"), a.signIn("teacher@example.com"), a.signIn("an@example.com")
	group := parse[created](t, admin.want(201, "", "POST", "/api/groups", `{"name":"Sales"}`)).ID
	admin.want(204, "", "POST", "/api/groups/"+str(group)+"/members", `{"user_ids":[`+str(an.ID)+`]}`)
	for i := range 2 {
		path, _, lessons := teacher.newCourse(1)
		teacher.want(200, "", "POST", path+"/publish", "")
		teacher.assign(path, str(an.ID), "")
		if i == 0 {
			learner.want(200, "", "POST", "/api/my"+strings.TrimPrefix(path, "/api")+"/lessons/"+str(lessons[0])+"/complete", "")
		}
	}
	if _, err := a.pool.Exec(t.Context(), "UPDATE enrollments SET due_at = now() - interval '1 day'"); err != nil {
		t.Fatal(err)
	}
	type report struct{ Rows []reportRow }
	for _, name := range []string{"people", "groups"} {
		teacher.want(403, "forbidden", "GET", "/api/reports/"+name, "")
		rows := parse[report](t, admin.want(200, "", "GET", "/api/reports/"+name, "")).Rows
		if last := rows[len(rows)-1]; last.Assigned != 2 || last.Completed != 1 || last.Overdue != 1 {
			t.Errorf("%s: %+v", name, rows)
		}
	}
	other := a.signIn("other@example.com")
	for _, c := range []struct {
		client  *client
		courses int
	}{{admin, 2}, {teacher, 2}, {other, 0}} {
		if rows := parse[report](t, c.client.want(200, "", "GET", "/api/reports/courses", "")).Rows; len(rows) != c.courses {
			t.Errorf("courses: %+v", rows)
		}
		b := c.client.want(200, "", "GET", "/api/reports/export?format=xlsx&group="+str(group), "").Body.Bytes()
		if rows, err := sheet.Read(b, 10); err != nil || len(rows) != c.courses+1 {
			t.Errorf("export: %q, %v", rows, err)
		}
	}
	admin.want(400, "invalid_input", "GET", "/api/reports/export?format=pdf", "")
}

func TestEvents(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	an := a.addUser("an@example.com", auth.Learner)
	admin := a.signIn("admin@example.com")
	admin.want(200, "", "PUT", "/api/users/"+str(an.ID), `{"name":"An","role":"instructor","disabled":true}`)
	for range 51 {
		admin.want(201, "", "POST", "/api/groups", fmt.Sprintf(`{"name":"G%d"}`, time.Now().UnixNano()))
	}
	type page struct {
		Events []struct{ Action, Details any }
		Next   *int64
	}
	first := parse[page](t, admin.want(200, "", "GET", "/api/events", ""))
	if len(first.Events) != 50 || first.Next == nil {
		t.Fatalf("%d events, next %v", len(first.Events), first.Next)
	}
	b := admin.want(200, "", "GET", "/api/events?before="+str(*first.Next), "").Body.String()
	for _, part := range []string{`"user.updated"`, `"role":"instructor"`, `"disabled":true`, `"before":"Test"`, `"user.signed_in"`, `"next":null`} {
		if !strings.Contains(b, part) {
			t.Errorf("missing %s in %s", part, b)
		}
	}
}

// Reads the log like the page does, from the newest entry.
func (c *client) events() []string {
	c.a.t.Helper()
	out := parse[struct {
		Events []struct {
			Action  string
			Target  string `json:"target_name"`
			Details json.RawMessage
		}
	}](c.a.t, c.want(200, "", "GET", "/api/events", ""))
	var lines []string
	for _, e := range out.Events {
		lines = append(lines, e.Action+" "+e.Target+" "+string(e.Details))
	}
	return lines
}

func TestEventsNameWhoIsAffected(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	admin := a.signIn("admin@example.com")
	person := func(name string) string {
		return str(parse[created](t, admin.want(201, "", "POST", "/api/users", fmt.Sprintf(`{"email":"%s@example.com","name":%q,"role":"learner","locale":"vi"}`, name, name))).ID)
	}
	an, binh := person("An"), person("Binh")
	kho := str(parse[created](t, admin.want(201, "", "POST", "/api/groups", `{"name":"Kho"}`)).ID)
	path, id, _ := admin.newCourse(1)
	admin.want(200, "", "POST", path+"/publish", "")
	admin.want(204, "", "POST", "/api/groups/"+kho+"/members", `{"user_ids":[`+an+`]}`)
	admin.assign(path, binh, kho)
	admin.want(204, "", "DELETE", "/api/groups/"+kho+"/courses/"+str(id), "")
	want := []string{
		`group.course_removed Kho {"course":"An toàn lao động"}`,
		`course.assigned An toàn lao động {"count":2,"names":["Kho","Binh"]}`,
		`group.members_added Kho {"count":1,"names":["An"]}`,
		`course.published An toàn lao động {}`,
		`course.created An toàn lao động {}`,
	}
	if got := admin.events()[:len(want)]; !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if d := enroll.Affected(30, make([]string, 30)); len(d["names"].([]string)) != 21 || d["count"] != 30 {
		t.Errorf("a long list was not shortened: %v", d)
	}
}

func TestBranding(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	admin, visitor := a.signIn("admin@example.com"), &client{a: a}
	visitor.want(404, "not_found", "GET", "/api/branding/logo", "")
	admin.want(400, "bad_color", "PUT", "/api/branding", `{"name":"Acme","color":"#ffff00"}`)
	admin.want(400, "bad_color", "PUT", "/api/branding", `{"name":"Acme","color":"red"}`)

	upload := func(kind string, data []byte) string {
		f := parse[struct {
			ID     string
			Upload files.Upload
		}](t, admin.want(201, "", "POST", "/api/files", fmt.Sprintf(`{"name":"logo","content_type":%q,"size":%d}`, kind, len(data))))
		admin.want(204, "", "PUT", "/api/files/"+f.ID+"/content", string(data))
		admin.want(200, "", "POST", "/api/files/"+f.ID+"/finish", "")
		return f.ID
	}
	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 50)...)
	admin.want(400, "bad_file", "PUT", "/api/branding", `{"name":"Acme","color":"#1d4ed8","logo_id":"`+upload("application/pdf", []byte("%PDF-1.4"))+`"}`)
	admin.want(200, "", "PUT", "/api/branding", `{"name":"Acme","color":"#1D4ED8","logo_id":"`+upload("image/png", png)+`"}`)
	admin.want(200, "", "PUT", "/api/branding", `{"name":"Acme Academy","color":"#1d4ed8"}`)
	if b := visitor.want(200, "", "GET", "/api/branding", "").Body.String(); !strings.Contains(b, "Acme Academy") || !strings.Contains(b, "logo?v=") {
		t.Error(b)
	}
	if w := visitor.want(http.StatusOK, "", "GET", "/api/branding/logo", ""); !bytes.Equal(w.Body.Bytes(), png) || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("wrong logo: %v", w.Header())
	}
	admin.want(200, "", "PUT", "/api/branding", `{"name":"Acme Academy","color":"#1d4ed8","remove_logo":true}`)
	visitor.want(404, "not_found", "GET", "/api/branding/logo", "")
	want := []string{
		`branding.changed Acme Academy {"logo":false}`,
		`branding.changed Acme Academy {"before":"Acme"}`,
		`branding.changed Acme {"logo":true,"color":"#1d4ed8","before":"Open LMS"}`,
	}
	if got := admin.events()[:len(want)]; !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestReminderSettings(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	admin := a.signIn("admin@example.com")
	const path = "/api/settings/reminders"
	if b := admin.want(200, "", "GET", path, "").Body.String(); !strings.Contains(b, `"days":[7,1]`) || !strings.Contains(b, `"overdue_every":7`) || !strings.Contains(b, `"time_zone":"UTC"`) {
		t.Error(b)
	}
	for _, bad := range []string{`{}`, `{"days":[1]}`, `{"overdue_every":7}`, `{"days":[-1],"overdue_every":7}`, `{"days":[91],"overdue_every":7}`,
		`{"days":[1],"overdue_every":-1}`, `{"days":[0,1,2,3,4,5,6,7,8,9,10],"overdue_every":7}`} {
		admin.want(400, "invalid_input", "PUT", path, bad)
	}
	if b := admin.want(200, "", "PUT", path, `{"days":[1,14,0,14],"overdue_every":3}`).Body.String(); !strings.Contains(b, `"days":[14,1,0]`) || !strings.Contains(b, `"overdue_every":3`) {
		t.Error(b)
	}
	if b := admin.want(200, "", "PUT", path, `{"days":[],"overdue_every":0}`).Body.String(); !strings.Contains(b, `"days":[]`) {
		t.Error(b)
	}
	if got := admin.events()[0]; got != "reminders.changed  {}" {
		t.Error(got)
	}
}

func TestDomain(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("admin@example.com", auth.Admin)
	admin := a.signIn("admin@example.com")
	set := func(status int, code, domain string) {
		t.Helper()
		admin.want(status, code, "PUT", "/api/branding", fmt.Sprintf(`{"name":"Acme","color":"#1d4ed8","domain":%q}`, domain))
	}
	for _, bad := range []string{"https://hoc.example.vn", "hoc.example.vn/lms", "-hoc.example.vn", "hoc..vn", "hoc.example.vn:", "hoc example", "evil.example@hoc.example.vn", strings.Repeat("a.", 130) + "vn"} {
		set(400, "bad_domain", bad)
	}
	set(200, "", " Hoc.example.vn ")
	link := func() string {
		return admin.want(200, "", "POST", "/api/users/1/password-link", "").Body.String()
	}
	if b := link(); !strings.Contains(b, `"https://hoc.example.vn/set-password#`) {
		t.Errorf("the link does not use the domain: %s", b)
	}
	// Changing something else keeps the domain.
	admin.want(200, "", "PUT", "/api/branding", `{"name":"Acme","color":"#1d4ed8"}`)
	if b := admin.want(200, "", "GET", "/api/branding", "").Body.String(); !strings.Contains(b, `"domain":"hoc.example.vn"`) {
		t.Error(b)
	}
	path, _, _ := admin.newCourse(0)
	chapter := parse[courseView](t, admin.want(200, "", "GET", path, "")).Chapters[0].ID
	embed := path + "/lessons/" + str(admin.addLesson(path, chapter, "Page", "embed"))
	admin.want(400, "bad_url", "PUT", embed, `{"title":"Page","url":"https://hoc.example.vn/users"}`)
	set(200, "", "")
	if b := link(); !strings.Contains(b, `"https://lms.example.com/set-password#`) {
		t.Errorf("the link does not use BASE_URL again: %s", b)
	}
}
