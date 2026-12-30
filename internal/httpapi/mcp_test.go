package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/1112145/open-lms/internal/auth"
)

type toolAnswer struct {
	Result struct {
		Content           []struct{ Type, Text string }
		StructuredContent json.RawMessage
		IsError           bool
	}
	Error *struct{ Message string }
}

// use calls a tool in the way of clients that know only the older protocol, such as Gemini.
func (as *assistant) use(name, args string) (text string, failed bool) {
	as.a.t.Helper()
	w := as.send("2025-06-18", fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args))
	out := parse[toolAnswer](as.a.t, w)
	if w.Code != 200 || out.Error != nil || len(out.Result.Content) != 1 || out.Result.Content[0].Type != "text" {
		as.a.t.Fatalf("%s: got %d %s", name, w.Code, w.Body)
	}
	text = out.Result.Content[0].Text
	if !out.Result.IsError && !reflect.DeepEqual(parseText[any](as.a.t, text), parseText[any](as.a.t, string(out.Result.StructuredContent))) {
		as.a.t.Errorf("%s: the text %s is not the structured content %s", name, text, out.Result.StructuredContent)
	}
	return text, out.Result.IsError
}

// gets calls a tool that has to work.
func (as *assistant) gets(name, args string) string {
	as.a.t.Helper()
	text, failed := as.use(name, args)
	if failed {
		as.a.t.Fatalf("%s %s: %s", name, args, text)
	}
	return text
}

// refuses calls a tool that has to answer with a problem that contains why.
func (as *assistant) refuses(why, name, args string) {
	as.a.t.Helper()
	if text, failed := as.use(name, args); !failed || !strings.Contains(text, why) {
		as.a.t.Errorf("%s %s: got %q, want a problem with %q", name, args, text, why)
	}
}

func contains(t testing.TB, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("%s is not in %s", p, text)
		}
	}
}

// Each kind of person sees other tools, also with the clients of the newest protocol.
func TestToolsOfEachPerson(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	a.addUser("teacher@example.com", auth.Instructor)
	an := a.addUser("an@example.com", auth.Learner)
	boss := a.addUser("boss@example.com", auth.Learner)
	if _, err := a.pool.Exec(t.Context(), "UPDATE users SET manager_id = $1 WHERE id = $2", boss.ID, an.ID); err != nil {
		t.Fatal(err)
	}
	learner := []string{"fetch", "get_my_course", "get_my_profile", "list_my_certificates", "list_my_courses", "search"}
	manager := append([]string{"get_team_member", "list_my_team"}, learner...)
	reads := append([]string{"find_people", "get_course", "get_lesson_draft", "get_progress_report", "list_course_learners", "list_courses"}, learner...)
	writes := []string{"add_lesson_draft", "add_quiz_questions", "assign_course", "create_course_draft", "update_lesson_draft"}
	for _, test := range []struct {
		who   *client
		write bool
		want  []string
	}{
		{a.signIn("an@example.com"), true, learner},
		{a.signIn("boss@example.com"), true, manager},
		{a.signIn("teacher@example.com"), false, reads},
		{a.signIn("teacher@example.com"), true, slices.Concat(reads, writes)},
		{admin, true, slices.Concat(reads, writes, []string{"get_training_overview"})},
	} {
		as := a.connect(test.who, "claude", claudeCallback, test.write)
		slices.Sort(test.want)

		// The old protocol, and the new one with the official client.
		old := parse[struct{ Result mcp.ListToolsResult }](t, as.send("2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)).Result.Tools
		session := as.modern()
		list, err := session.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if list.CacheScope != "private" {
			t.Errorf("the list may be cached as %q", list.CacheScope)
		}
		for _, tools := range [][]*mcp.Tool{old, list.Tools} {
			var got []string
			for _, tool := range tools {
				got = append(got, tool.Name)
			}
			if slices.Sort(got); !slices.Equal(got, test.want) {
				t.Errorf("got  %v\nwant %v", got, test.want)
			}
		}
		if v := session.InitializeResult().ProtocolVersion; v != "2026-07-28" {
			t.Errorf("the official client speaks %s", v)
		}
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: profileTool})
		if err != nil || res.IsError {
			t.Fatalf("%+v %v", res, err)
		}
		contains(t, res.Content[0].(*mcp.TextContent).Text, `@example.com"`)
	}

	// What is not in the list does not work either.
	as := a.connect(a.signIn("an@example.com"), "claude", claudeCallback, true)
	for _, name := range append(writes, "list_my_team", "list_courses", "get_training_overview") {
		as.refuses("may not do that", name, "{}")
	}
	as = a.connect(a.signIn("teacher@example.com"), "claude", claudeCallback, false)
	as.refuses("may only read", "add_lesson_draft", `{}`)
	if b := as.send("2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"drop_table"}}`).Body.String(); !strings.Contains(b, "unknown tool") {
		t.Error(b)
	}
}

// modern connects the official client.
func (as *assistant) modern() *mcp.ClientSession {
	as.a.t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: "https://lms.example.com/mcp", HTTPClient: &http.Client{Transport: as}, DisableStandaloneSSE: true}, nil)
	if err != nil {
		as.a.t.Fatal(err)
	}
	as.a.t.Cleanup(func() { _ = session.Close() })
	return session
}

func (as *assistant) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+as.access)
	r.RequestURI = ""
	if r.Body == nil {
		r.Body = http.NoBody
	}
	w := httptest.NewRecorder()
	as.a.handler.ServeHTTP(w, r)
	return w.Result(), nil
}

// Gemini refuses tools whose descriptions have references or lists of types.
func TestToolDescriptions(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	as := a.connect(admin, "gemini", geminiCallback, true)
	w := as.send("", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"Google","version":"1"}}}`)
	hello := parse[struct {
		Result struct {
			ProtocolVersion, Instructions string
			ServerInfo                    struct{ Title string }
		}
	}](t, w).Result
	if hello.ProtocolVersion != "2025-06-18" || hello.ServerInfo.Title != "Open LMS" || len(hello.Instructions) < 100 || len(hello.Instructions) > 512 {
		t.Errorf("unexpected greeting: %+v", hello)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("the answer is %s", ct)
	}
	if code := as.send("2025-06-18", `{"jsonrpc":"2.0","method":"notifications/initialized"}`).Code; code != 202 {
		t.Errorf("a notification: got %d", code)
	}
	body := as.send("2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`).Body.String()
	for _, bad := range []string{`"$ref"`, `"$defs"`, `"type":[`, `"null"`} {
		if strings.Contains(body, bad) {
			t.Errorf("the descriptions have %s", bad)
		}
	}
	for _, tool := range parse[struct{ Result mcp.ListToolsResult }](t, as.send("2025-06-18", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)).Result.Tools {
		schema, _ := tool.InputSchema.(map[string]any)
		if _, ok := schema["properties"].(map[string]any); !ok || schema["type"] != "object" {
			t.Errorf("%s has the parameters %v", tool.Name, schema)
		}
		if tool.Title == "" || tool.Annotations == nil || tool.Annotations.DestructiveHint == nil || len(tool.Name) > 64 || len(tool.Description) > 1024 {
			t.Errorf("%s is not described", tool.Name)
		}
		write := strings.HasPrefix(tool.Name, "add_") || slices.Contains([]string{"assign_course", "create_course_draft", "update_lesson_draft"}, tool.Name)
		if tool.Annotations.ReadOnlyHint == write || *tool.Annotations.DestructiveHint != (tool.Name == "update_lesson_draft") {
			t.Errorf("%s has the wrong hints", tool.Name)
		}
		scope := fmt.Sprint(tool.Meta["securitySchemes"])
		if want := map[bool]string{false: "[map[scopes:[lms.read] type:oauth2]]", true: "[map[scopes:[lms.write] type:oauth2]]"}[write]; scope != want {
			t.Errorf("%s needs %s", tool.Name, scope)
		}
	}
	r := httptest.NewRequest("GET", "https://lms.example.com/mcp", nil)
	r.Header.Set("Authorization", "Bearer "+as.access)
	rec := httptest.NewRecorder()
	if a.handler.ServeHTTP(rec, r); rec.Code != 405 {
		t.Errorf("GET: got %d", rec.Code)
	}
}

func TestToolsForLearners(t *testing.T) {
	a, _ := newAssistantApp(t, true)
	a.addUser("teacher@example.com", auth.Instructor)
	an := a.addUser("an@example.com", auth.Learner)
	teacher, learner := a.signIn("teacher@example.com"), a.signIn("an@example.com")

	// A course in a fixed order: two pages, a video and a quiz.
	path, id, lessons := teacher.newCourse(2)
	chapter := parse[courseView](t, teacher.want(200, "", "GET", path, "")).Chapters[0].ID
	teacher.setCourse(204, "", id, "An toàn lao động", `,"ordered":true`)
	long := strings.Repeat("<p>"+strings.Repeat("Đeo kính. ", 100)+"</p>", 60)
	teacher.want(200, "", "PUT", path+"/lessons/"+str(lessons[0]), `{"title":"Kính bảo hộ","body":"`+long+`<p>Hết & <strong>xong</strong>.</p>"}`)
	teacher.want(200, "", "PUT", path+"/lessons/"+str(lessons[1]), `{"title":"Găng tay","body":"<p>Găng tay da.</p>"}`)
	srt := teacher.uploadTo("/api/files", "a.vi.srt", "", []byte("1\n00:00:01,000 --> 00:00:02,500\nXin chào\n"))
	vtt := teacher.uploadTo("/api/files", "a.en.vtt", "", []byte("WEBVTT\n\n00:01.000 --> 00:02.500\nHello ladder\n"))
	video := teacher.uploadTo("/api/files", "a.mp4", "video/mp4", []byte("x"))
	film := teacher.addLesson(path, chapter, "Film", "file")
	teacher.want(200, "", "PUT", path+"/lessons/"+str(film), fmt.Sprintf(`{"title":"Film","body":"","url":"","file_id":%q,"must_play":false,"subtitles":[{"language":"vi","file_id":%q},{"language":"en","file_id":%q}]}`, video.ID, srt.ID, vtt.ID))
	quiz := teacher.addLesson(path, chapter, "Quiz", "quiz")
	question := parse[created](t, teacher.want(201, "", "POST", path+"/questions", `{"type":"true_false","prompt":"SECRET QUESTION","correct":[0]}`)).ID
	teacher.want(200, "", "PUT", path+"/lessons/"+str(quiz), fmt.Sprintf(`{"title":"Quiz","body":"<p>Good luck</p>","url":"","file_id":null,"must_play":false,"quiz":{"question_ids":[%d],"pass_score":100,"max_attempts":2,"show_answers":true}}`, question))
	teacher.want(200, "", "POST", path+"/publish", "")
	hidden, hiddenLesson := teacher.published("Bí mật")

	as := a.connect(learner, "chatgpt", chatGPTCallback, true)
	if got := as.gets("list_my_courses", "{}"); got != `{"courses":[],"paths":[]}` {
		t.Error(got)
	}
	as.refuses("nothing with this ID", "get_my_course", `{"course_id":`+str(id)+`}`)
	teacher.assign(path, str(an.ID), "")

	contains(t, as.gets("get_my_profile", "{}"), `"email":"an@example.com"`, `"id":"`+str(an.ID)+`"`)
	contains(t, as.gets("list_my_courses", `{"status":"open"}`), `"title":"An toàn lao động"`, `"status":"not_started"`, `"overdue":false`, `"url":"https://lms.example.com/learn/`+str(id)+`"`)
	for _, status := range []string{"overdue", "completed"} {
		if got := as.gets("list_my_courses", `{"status":"`+status+`"}`); got != `{"courses":[],"paths":[]}` {
			t.Error(got)
		}
	}
	if _, failed := as.use("list_my_courses", `{"status":"lost"}`); !failed {
		t.Error("an unknown status was accepted")
	}
	if _, err := a.pool.Exec(t.Context(), "UPDATE enrollments SET due_at = '2026-03-01T16:59:59Z' WHERE user_id = $1", an.ID); err != nil {
		t.Fatal(err)
	}
	contains(t, as.gets("list_my_courses", `{"status":"overdue"}`), `"overdue":true`, `"due_at":"2026-03-01T16:59:59Z"`)

	name := func(lesson int64) string { return fmt.Sprintf("%d-%d", id, lesson) }
	course := parseText[struct {
		Lessons []struct {
			ID, URL      string
			Done, Locked bool
		}
	}](t, as.gets("get_my_course", `{"course_id":`+str(id)+`}`))
	if l := course.Lessons; len(l) != 4 || l[0].ID != name(lessons[0]) || l[0].Locked || !l[1].Locked || l[1].URL != fmt.Sprintf("https://lms.example.com/learn/%d/%d", id, lessons[1]) {
		t.Fatalf("unexpected lessons: %+v", l)
	}

	// A long lesson has parts, which put together are the whole lesson.
	type page struct {
		ID, Title, Text, URL string
		Metadata             map[string]string
	}
	var text []string
	next := name(lessons[0])
	for next != "" {
		p := parseText[page](t, as.gets("fetch", `{"id":"`+next+`"}`))
		if p.ID != next || p.Title != "Kính bảo hộ" || p.Metadata["course"] != "An toàn lao động" || p.Metadata["kind"] != "page" {
			t.Errorf("unexpected lesson: %s %s %v", p.ID, p.Title, p.Metadata)
		}
		text = append(text, p.Text)
		next = p.Metadata["next_id"]
	}
	if all := strings.Join(text, "\n\n"); len(text) != 2 || strings.Count(all, "Đeo kính.") != 6000 || !strings.HasSuffix(all, "Hết & xong.") {
		t.Errorf("%d parts, which end with %q", len(text), text[len(text)-1][len(text[len(text)-1])-40:])
	}
	for _, bad := range []string{name(lessons[0]) + "-3", name(lessons[0]) + "-0", name(0), "x", "1", "1-2-3-4", str(hidden) + "-" + str(hiddenLesson), str(hidden) + "-" + str(lessons[0])} {
		as.refuses("nothing with this ID", "fetch", `{"id":"`+bad+`"}`)
	}

	// Reading completes nothing, and what is locked for the person is locked here.
	as.refuses("opens once the lessons before it are done", "fetch", `{"id":"`+name(lessons[1])+`"}`)
	learner.complete(200, "", id, lessons[0])
	contains(t, as.gets("fetch", `{"id":"`+name(lessons[1])+`"}`), "Găng tay da.")
	as.refuses("opens once", "fetch", `{"id":"`+name(film)+`"}`)
	learner.complete(200, "", id, lessons[1])
	contains(t, as.gets("fetch", `{"id":"`+name(film)+`"}`), "a.mp4", "Hello ladder")
	learner.complete(200, "", id, film)
	if got := as.gets("fetch", `{"id":"`+name(quiz)+`"}`); strings.Contains(got, "SECRET") || !strings.Contains(got, "Good luck") || !strings.Contains(got, "This is a quiz") {
		t.Error(got)
	}
	contains(t, as.gets("list_my_courses", "{}"), `"status":"in_progress"`, `"lessons_done":3`)

	found := func(query string) (titles []string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"query": query})
		for _, r := range parseText[struct {
			Results []struct{ ID, Title, URL string }
		}](t, as.gets("search", string(b))).Results {
			titles = append(titles, r.Title)
			if !strings.HasPrefix(r.URL, "https://lms.example.com/learn/") {
				t.Errorf("%s is at %s", r.Title, r.URL)
			}
		}
		return
	}
	if got := found("gang TAY"); len(got) != 1 || got[0] != "An toàn lao động: Găng tay" {
		t.Errorf("found %v", got)
	}
	for _, query := range []string{"", "???", "SECRET", "bí mật", "\x00"} {
		if got := found(query); len(got) != 0 {
			t.Errorf("%q finds %v", query, got)
		}
	}

	if got := as.gets("list_my_certificates", "{}"); !strings.Contains(got, `"certificates":[]`) {
		t.Error(got)
	}
}

func parseText[T any](t testing.TB, text string) (v T) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return v
}

func TestToolsForManagersAndReports(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	a.addUser("teacher@example.com", auth.Instructor)
	boss, an, other := a.addUser("boss@example.com", auth.Learner), a.addUser("an@example.com", auth.Learner), a.addUser("other@example.com", auth.Learner)
	if _, err := a.pool.Exec(t.Context(), "UPDATE users SET manager_id = $1 WHERE id = $2", boss.ID, an.ID); err != nil {
		t.Fatal(err)
	}
	teacher := a.signIn("teacher@example.com")
	id, lesson := teacher.published("Fire")
	teacher.assign("/api/courses/"+str(id), str(an.ID)+","+str(other.ID), "")
	a.signIn("an@example.com").complete(200, "", id, lesson)

	as := a.connect(a.signIn("boss@example.com"), "claude", claudeCallback, true)
	contains(t, as.gets("list_my_team", "{}"), `"email":"an@example.com"`, `"assigned":1`, `"completed":1`, `"overdue":0`)
	contains(t, as.gets("get_team_member", `{"person_id":`+str(an.ID)+`}`), `"title":"Fire"`, `"completed_at":"`, `"url":"https://lms.example.com/team/`+str(an.ID)+`"`)
	as.refuses("nothing with this ID", "get_team_member", `{"person_id":`+str(other.ID)+`}`)
	as.refuses("nothing with this ID", "list_my_team", `{"person_id":`+str(other.ID)+`}`)

	as = a.connect(admin, "claude", claudeCallback, true)
	contains(t, as.gets("get_training_overview", "{}"), `"assigned":2`, `"completed":1`, `"days":[`)
	for by, want := range map[string]string{"courses": `"name":"Fire"`, "people": `"an@example.com"`, "groups": `"rows":[]`, "paths": `"rows":[]`} {
		contains(t, as.gets("get_progress_report", `{"by":"`+by+`"}`), want)
	}
	if _, failed := as.use("get_progress_report", `{"by":"../users"}`); !failed {
		t.Error("an unknown report was accepted")
	}
	if got := as.gets("get_progress_report", fmt.Sprintf(`{"by":"people","next":%d}`, other.ID+100)); got != `{"rows":[]}` {
		t.Error(got)
	}
}

func TestToolsForInstructors(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	a.addUser("teacher@example.com", auth.Instructor)
	a.addUser("other@example.com", auth.Instructor)
	an := a.addUser("an@example.com", auth.Learner)
	teacher, other := a.signIn("teacher@example.com"), a.signIn("other@example.com")
	foreign, foreignLesson := other.published("Foreign ladder")
	as := a.connect(teacher, "claude", claudeCallback, true)

	made := parseText[struct {
		CourseID int64 `json:"course_id"`
		URL      string
	}](t, as.gets("create_course_draft", `{"title":" Ladders ","description":"Safe work","language":"en","lessons":[
		{"title":"Setup","body":"<h2>Angle</h2><p onclick=\"x()\">75 degrees<script>alert(1)</script></p>"},
		{"title":"Climbing","body":"Three points.\n\nOne < two\nlines."}],
		"questions":[{"question":"Which angle?","options":["45","75"],"answers":["75"]},{"question":"What is safe?","options":["a","b","c"],"answers":["a","c"]}]}`))
	path := "/api/courses/" + str(made.CourseID)
	if made.URL != "https://lms.example.com/courses/"+str(made.CourseID) {
		t.Error(made.URL)
	}
	contains(t, as.gets("list_courses", `{"query":"ladd"}`), `"title":"Ladders"`, `"published":false`)
	if got := as.gets("list_courses", "{}"); strings.Contains(got, "Foreign") {
		t.Error(got)
	}
	type draft struct {
		NeedsReview bool `json:"needs_review"`
		Changed     bool
		Chapters    []struct {
			Lessons []struct{ ID, Title, Kind string }
		}
	}
	show := func() draft {
		t.Helper()
		return parseText[draft](t, as.gets("get_course", `{"course_id":`+str(made.CourseID)+`}`))
	}
	c := show()
	if !c.NeedsReview || len(c.Chapters) != 1 || len(c.Chapters[0].Lessons) != 3 || c.Chapters[0].Lessons[2].Kind != "quiz" {
		t.Fatalf("unexpected course: %+v", c)
	}
	setup, climbing := c.Chapters[0].Lessons[0].ID, c.Chapters[0].Lessons[1].ID
	got := as.gets("get_lesson_draft", `{"lesson_id":"`+setup+`"}`)
	if contains(t, got, `<h2>Angle</h2><p>75 degrees`); strings.Contains(got, "script") || strings.Contains(got, "onclick") {
		t.Error(got)
	}
	contains(t, as.gets("get_lesson_draft", `{"lesson_id":"`+climbing+`"}`), `<p>Three points.</p><p>One &lt; two<br`)

	// Nothing of it reaches learners before a person has looked at it.
	as.refuses("published course", "assign_course", fmt.Sprintf(`{"course_id":%d,"user_ids":[%d]}`, made.CourseID, an.ID))
	teacher.want(409, "review_required", "POST", path+"/publish", "")
	teacher.want(204, "", "POST", path+"/review", "")
	teacher.want(200, "", "POST", path+"/publish", "")
	if c = show(); c.NeedsReview || c.Changed {
		t.Errorf("unexpected course: %+v", c)
	}
	added := parseText[struct {
		LessonID string `json:"lesson_id"`
	}](t, as.gets("add_lesson_draft", fmt.Sprintf(`{"course_id":%d,"title":"Storing","body":"<p>In a dry place</p>"}`, made.CourseID))).LessonID
	if c = show(); !c.NeedsReview || !c.Changed || len(c.Chapters[0].Lessons) != 4 || c.Chapters[0].Lessons[3].ID != added {
		t.Errorf("unexpected course: %+v", c)
	}
	teacher.want(409, "review_required", "POST", path+"/publish", "")
	teacher.want(204, "", "POST", path+"/review", "")
	teacher.want(200, "", "POST", path+"/publish", "")
	as.gets("update_lesson_draft", `{"lesson_id":"`+setup+`","body":"<p>Four to one</p>"}`)
	contains(t, as.gets("get_lesson_draft", `{"lesson_id":"`+setup+`"}`), `"title":"Setup"`, "Four to one")
	contains(t, as.gets("fetch", `{"id":"`+setup+`"}`), "75 degrees", "/courses/"+str(made.CourseID)+"/lessons/")
	teacher.want(409, "review_required", "POST", path+"/publish", "")
	as.gets("update_lesson_draft", `{"lesson_id":"`+setup+`","title":"Set up"}`)
	contains(t, as.gets("get_lesson_draft", `{"lesson_id":"`+setup+`"}`), `"title":"Set up"`, "Four to one")

	quizID := c.Chapters[0].Lessons[2].ID
	as.refuses("kind page", "update_lesson_draft", `{"lesson_id":"`+quizID+`","title":"x"}`)
	as.refuses("neither", "update_lesson_draft", `{"lesson_id":"`+setup+`"}`)
	as.refuses("empty", "add_lesson_draft", fmt.Sprintf(`{"course_id":%d,"title":"x","body":" "}`, made.CourseID))
	as.refuses("title", "add_lesson_draft", fmt.Sprintf(`{"course_id":%d,"title":"a\nb","body":"x"}`, made.CourseID))
	as.refuses("1 to 50 lessons", "create_course_draft", `{"title":"x","lessons":[]}`)

	contains(t, as.gets("add_quiz_questions", fmt.Sprintf(`{"course_id":%d,"questions":[{"question":"New?","options":["Yes","No"],"answers":["No"]}]}`, made.CourseID)), `"added":1`)
	contains(t, teacher.want(200, "", "GET", path+"/questions", "").Body.String(), "New?", "Which angle?")
	for why, q := range map[string]string{
		"not one of the options": `{"question":"a","options":["x","y"],"answers":["z"]}`,
		"same option twice":      `{"question":"a","options":["x","x"],"answers":["x"]}`,
		"at least one answer":    `{"question":"a","options":["x","y"],"answers":[]}`,
	} {
		as.refuses(why, "add_quiz_questions", fmt.Sprintf(`{"course_id":%d,"questions":[{"question":"b","options":["x","y"],"answers":["x"]},%s]}`, made.CourseID, q))
	}
	if n := strings.Count(teacher.want(200, "", "GET", path+"/questions", "").Body.String(), `"prompt"`); n != 3 {
		t.Errorf("there are %d questions, want 3", n)
	}

	// The courses of others.
	for name, args := range map[string]string{
		"get_course": `{"course_id":%d}`, "list_course_learners": `{"course_id":%d}`, "add_lesson_draft": `{"course_id":%d,"title":"x","body":"x"}`,
		"assign_course": fmt.Sprintf(`{"course_id":%%d,"user_ids":[%d]}`, an.ID), "add_quiz_questions": `{"course_id":%d,"questions":[{"question":"b","options":["x","y"],"answers":["x"]}]}`,
	} {
		text, failed := as.use(name, fmt.Sprintf(args, foreign))
		if !failed || !strings.Contains(text, "may not") {
			t.Errorf("%s with the course of somebody else: %s", name, text)
		}
	}
	for _, name := range []string{"fetch", "get_lesson_draft"} {
		key := map[string]string{"fetch": "id"}[name]
		if key == "" {
			key = "lesson_id"
		}
		if text, failed := as.use(name, fmt.Sprintf(`{%q:"%d-%d"}`, key, foreign, foreignLesson)); !failed {
			t.Errorf("%s with the course of somebody else: %s", name, text)
		}
	}
	if got := as.gets("search", `{"query":"ladder"}`); strings.Contains(got, "Foreign") {
		t.Error(got)
	}
	contains(t, a.connect(admin, "claude", claudeCallback, false).gets("search", `{"query":"ladder"}`), "Foreign ladder")

	// Assigning.
	contains(t, as.gets("find_people", `{"query":"an@"}`), `"id":`+str(an.ID))
	give := func(more string) string { return fmt.Sprintf(`{"course_id":%d%s}`, made.CourseID, more) }
	as.refuses("at least one person", "assign_course", give(""))
	as.refuses("in the past", "assign_course", give(`,"user_ids":[`+str(an.ID)+`],"due_on":"2020-01-01"`))
	as.refuses("has to be a date", "assign_course", give(`,"user_ids":[`+str(an.ID)+`],"due_on":"tomorrow"`))
	day := time.Now().AddDate(0, 0, 7).UTC().Format(time.DateOnly)
	contains(t, as.gets("assign_course", give(`,"user_ids":[`+str(an.ID)+`],"due_on":"`+day+`"`)), day+"T23:59:59Z")
	contains(t, as.gets("list_course_learners", give("")), `"email":"an@example.com"`, day+"T23:59:59Z")

	log := admin.want(200, "", "GET", "/api/events", "").Body.String()
	contains(t, log, `"via":"claude"`)
	if n := strings.Count(log, `"via"`); n < 1 || strings.Contains(log, "Four to one") {
		t.Errorf("%d entries: %s", n, log)
	}
}

func TestToolLimits(t *testing.T) {
	a, admin := newAssistantApp(t, true)
	as := a.connect(admin, "claude", claudeCallback, true)
	for range 120 {
		as.gets("get_my_profile", "{}")
	}
	as.refuses("too many calls", "get_my_profile", "{}")

	// A panic must not end the server.
	b := newToolbox(auth.NewLimiter(1, time.Minute), time.UTC)
	guarded := b.guard(func(context.Context, string, mcp.Request) (mcp.Result, error) { panic("x") })
	if res, err := guarded(t.Context(), "tools/list", &mcp.ListToolsRequest{}); err == nil || res != nil {
		t.Errorf("got %v %v", res, err)
	}
	// What went wrong inside stays there.
	if err := explain(t.Context(), "x", errors.New("connection to 10.0.0.1 failed")); strings.Contains(err.Error(), "10.0.0.1") {
		t.Error(err)
	}
}

func TestLocalTimes(t *testing.T) {
	zone, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	in := `{"due_at":"2026-03-01T16:59:59.5Z","text":"at 2026-03-01T16:59:59Z","bad":"2026-99-01T16:59:59Z"}`
	want := `{"due_at":"2026-03-01T23:59:59+07:00","text":"at 2026-03-01T16:59:59Z","bad":"2026-99-01T16:59:59Z"}`
	if got := string(localTimes([]byte(in), zone)); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestSplit(t *testing.T) {
	for in, want := range map[string][]string{
		"": {""}, "abc": {"abc"}, "aaa\nbbb": {"aaa", "bbb"}, "ăăăăăăăă": {"ăăăăă", "ăăă"}, "a\nbcdefgh": {"a\nbcd", "efgh"},
	} {
		if got := split(in, 5); !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
