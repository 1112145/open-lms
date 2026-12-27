package httpapi

import (
	"fmt"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/sheet"
	"github.com/1112145/open-lms/internal/survey"
)

type surveyResult struct {
	LessonID  int64 `json:"lesson_id"`
	Anonymous bool
	Responses int
	Questions []survey.Result
}

func TestSurvey(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	a.addUser("other@example.com", auth.Instructor)
	an, binh := a.addUser("an@example.com", auth.Learner).ID, a.addUser("binh@example.com", auth.Learner).ID
	teacher, anClient, binhClient := a.signIn("teacher@example.com"), a.signIn("an@example.com"), a.signIn("binh@example.com")
	path, id, _ := teacher.newCourse(0)
	chapter := parse[courseView](t, teacher.want(200, "", "GET", path, "")).Chapters[0].ID
	lesson := teacher.addLesson(path, chapter, "Survey", "survey")
	draft := path + "/lessons/" + str(lesson)
	teacher.want(409, "incomplete_lesson", "POST", path+"/publish", "")

	type view struct{ Survey survey.Settings }
	save := func(anonymous bool, prompt string) {
		t.Helper()
		q := parse[view](t, teacher.want(200, "", "PUT", draft, fmt.Sprintf(`{"title":"Survey","body":"","url":"","file_id":null,"must_play":false,"survey":{"anonymous":%t,"questions":[
			{"id":100,"type":"rating","prompt":%q,"options":[],"required":true},
			{"id":101,"type":"multiple","prompt":"What helped?","options":["Videos","Quiz"],"required":false},
			{"id":102,"type":"text","prompt":"What else?","options":[],"required":false}]}}`, anonymous, prompt))).Survey.Questions
		if len(q) != 3 || q[0].ID != 100 || q[2].ID != 102 {
			t.Errorf("the IDs changed: %+v", q)
		}
	}
	if got := parse[view](t, teacher.want(200, "", "GET", draft, "")).Survey; !got.Anonymous || len(got.Questions) != 0 {
		t.Errorf("a new survey: %+v", got)
	}
	teacher.want(400, "invalid_input", "PUT", draft, `{"title":"x","body":"","url":"","file_id":null,"must_play":false,"survey":{"anonymous":true,"questions":[{"id":0,"type":"single","prompt":"x","options":["a"],"required":true}]}}`)
	save(true, "Useful?")
	teacher.want(200, "", "POST", path+"/publish", "")
	teacher.assign(path, str(an)+","+str(binh), "")

	my := fmt.Sprintf("/api/my/courses/%d/lessons/%d", id, lesson)
	if got := parse[view](t, anClient.want(200, "", "GET", my, "")).Survey; !got.Anonymous || got.Questions[1].Options[1] != "Quiz" {
		t.Errorf("a learner sees %+v", got)
	}
	anClient.want(400, "invalid_input", "POST", my+"/complete", "")
	for _, wrong := range []string{
		`{"anonymous":true,"answers":{"101":["Videos"]}}`,              // the rating is required
		`{"anonymous":true,"answers":{"100":["5"],"101":["Exam"]}}`,    // no such option
		`{"anonymous":true,"answers":{"100":["5"],"105":["Removed"]}}`, // no such question
		`{"anonymous":false,"answers":{"100":["5"]}}`,                  // the page has promised something else
	} {
		anClient.want(409, "survey_changed", "POST", my+"/survey", wrong)
	}
	anClient.want(400, "invalid_input", "POST", my+"/survey", `{"answers":{"100":["5"]}}`)
	done := parse[myCourseView](t, anClient.want(200, "", "POST", my+"/survey", `{"anonymous":true,"answers":{"100":["5"],"101":["Quiz","Videos"],"102":["=1+1"]}}`))
	if done.CompletedAt == nil {
		t.Error("answering the survey should complete the course")
	}
	anClient.want(409, "survey_changed", "POST", my+"/survey", `{"anonymous":true,"answers":{"100":["1"]}}`)

	results := path + "/surveys"
	a.signIn("other@example.com").want(404, "not_found", "GET", results, "")
	anClient.want(403, "forbidden", "GET", results, "")
	read := func() (surveyResult, string) {
		t.Helper()
		b := teacher.want(200, "", "GET", results, "")
		return parse[struct{ Surveys []surveyResult }](t, b).Surveys[0], b.Body.String()
	}
	export := func(format string) string {
		t.Helper()
		rows, err := sheet.Read(teacher.want(200, "", "GET", results+"/"+str(lesson)+"/export?format="+format, "").Body.Bytes(), 10)
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, r := range rows {
			lines = append(lines, strings.Join(r, "|"))
		}
		return strings.Join(lines, "\n")
	}
	r, body := read()
	if r.LessonID != lesson || r.Responses != 1 || *r.Questions[0].Average != 5 || r.Questions[1].Counts[0].Count != 1 || r.Questions[2].Texts[0].Text != "=1+1" {
		t.Errorf("results: %+v", r)
	}
	// Nothing may lead back to the person.
	var traces int
	if err := a.pool.QueryRow(t.Context(), "SELECT count(*) FROM survey_responses WHERE user_id IS NOT NULL OR submitted_at IS NOT NULL OR substr(id::text, 15, 1) <> '4'").Scan(&traces); err != nil || traces != 0 {
		t.Errorf("%d responses can be traced, %v", traces, err)
	}
	if got := export("csv"); strings.Contains(body+got, "example.com") || got != "Useful?|What helped?|What else?\n5|Quiz; Videos|'=1+1" {
		t.Errorf("anonymous export: %s", got)
	}

	// The next version shows names. What was answered before stays anonymous.
	save(false, "How useful?")
	teacher.want(200, "", "POST", path+"/publish", "")
	binhClient.want(409, "survey_changed", "POST", my+"/survey", `{"anonymous":true,"answers":{"100":["2"]}}`)
	binhClient.want(200, "", "POST", my+"/survey", `{"anonymous":false,"answers":{"100":["2"],"102":["Nothing"]}}`)
	r, _ = read()
	if r.Responses != 2 || *r.Questions[0].Average != 3.5 || r.Questions[0].Prompt != "How useful?" {
		t.Errorf("results of both versions: %+v", r)
	}
	for _, w := range r.Questions[2].Texts {
		if named := w.Text == "Nothing"; named != (w.Name != "") || named != (w.SubmittedAt != nil) {
			t.Errorf("unexpected name: %+v", w)
		}
	}
	if got := export("xlsx"); !strings.HasPrefix(got, "Name|Email|Date|How useful?|") || !strings.Contains(got, "|binh@example.com|20") || strings.Contains(got, "an@example.com") {
		t.Errorf("export with names: %s", got)
	}
	teacher.want(400, "invalid_input", "GET", results+"/"+str(lesson)+"/export?format=pdf", "")
	teacher.want(404, "not_found", "GET", results+"/999/export?format=csv", "")
}
