package httpapi

import (
	"fmt"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/auth"
)

type importView struct {
	Format    string
	Saved     bool
	Questions []struct {
		ID     int64
		Row    int
		Prompt string
		Type   string
	}
	Problems []struct {
		Row                  int
		Prompt, Error, Value string
	}
}

func (v importView) String() string {
	var parts []string
	for _, q := range v.Questions {
		parts = append(parts, fmt.Sprintf("%d %s", q.Row, q.Prompt))
	}
	for _, p := range v.Problems {
		parts = append(parts, fmt.Sprintf("%d %s %s", p.Row, p.Prompt, p.Error))
	}
	return strings.Join(parts, ", ")
}

func TestQuestionImport(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	a.addUser("other@example.com", auth.Instructor)
	teacher := a.signIn("teacher@example.com")
	course, _, _ := teacher.newCourse(0)
	path := course + "/questions"
	bank := func() string {
		t.Helper()
		var parts []string
		for _, q := range parse[struct{ Questions []struct{ Prompt string } }](t, teacher.want(200, "", "GET", path, "")).Questions {
			parts = append(parts, q.Prompt)
		}
		return strings.Join(parts, " ")
	}
	load := func(query, file string) importView {
		t.Helper()
		return parse[importView](t, teacher.want(200, "", "POST", path+"/import"+query, file))
	}
	file := "Q1\nA. a\nB. b\nANSWER: B\n\nQ2\nA. a\nB. b\n\nQ3\nA. a\nB. b\nANSWER: A, B"

	// The preview shows the problems and saves nothing.
	want := "1 Q1, 10 Q3, 6 Q2 question_answer_line"
	if v := load("?preview=1", file); v.Saved || v.Format != "aiken" || v.String() != want || v.Questions[0].ID != 0 {
		t.Errorf("preview: %+v", v)
	}
	if got := bank(); got != "" {
		t.Errorf("the preview saved %s", got)
	}

	v := load("", file)
	if !v.Saved || v.String() != want || v.Questions[0].ID == 0 || v.Questions[1].ID != v.Questions[0].ID+1 {
		t.Errorf("import: %+v", v)
	}
	if got := bank(); got != "Q1 Q3" {
		t.Errorf("the bank has %s", got)
	}

	// The corrected file adds only the question that was missing.
	file = strings.Replace(file, "\n\nQ3", "\nANSWER: A\n\nQ3", 1)
	preview := load("?preview=1", file)
	if preview.Questions[0].ID != v.Questions[0].ID || preview.Questions[1].ID != 0 || len(preview.Problems) != 0 {
		t.Errorf("second preview: %+v", preview)
	}
	if again := load("", file); again.Questions[1].Prompt != "Q2" || again.Questions[1].ID <= v.Questions[1].ID || bank() != "Q1 Q3 Q2" {
		t.Errorf("second import: %+v, the bank has %s", again, bank())
	}
	if again := load("", file); !again.Saved || bank() != "Q1 Q3 Q2" {
		t.Errorf("third import: %+v, the bank has %s", again, bank())
	}

	// A question written by hand is recognized too.
	teacher.want(201, "", "POST", path, `{"type":"gap","prompt":"One ___ three","accepted":[["two","2"]]}`)
	if v := load("?preview=1", "One {=two =2} three"); v.Format != "gift" || v.Questions[0].ID == 0 {
		t.Errorf("a known question: %+v", v)
	}

	teacher.want(400, "no_questions", "POST", path+"/import", "Just a text.")
	teacher.want(400, "bad_file", "POST", path+"/import", "\x00\x01")
	teacher.want(413, "file_too_large", "POST", path+"/import", strings.Repeat("a", 10<<20+1))
	a.signIn("other@example.com").want(404, "not_found", "POST", path+"/import", file)

	var many strings.Builder
	for i := range 1997 {
		fmt.Fprintf(&many, "M%d {T}\n\n", i)
	}
	teacher.want(409, "too_many_questions", "POST", path+"/import?preview=1", many.String())
	teacher.want(409, "too_many_questions", "POST", path+"/import", strings.Repeat("x {}\n\n", 2001))
	fits := strings.Replace(many.String(), "M0 {T}", "", 1)
	if v := load("", fits); len(v.Questions) != 1996 {
		t.Errorf("imported %d of 1996 questions", len(v.Questions))
	}
	teacher.want(409, "too_many_questions", "POST", path, `{"type":"true_false","prompt":"One more","correct":[0]}`)
}

func TestQuestionSample(t *testing.T) {
	a := newApp(t, nil)
	a.addUser("teacher@example.com", auth.Instructor)
	teacher := a.signIn("teacher@example.com")
	course, _, _ := teacher.newCourse(0)
	for _, locale := range []string{"en", "vi"} {
		if _, err := a.pool.Exec(t.Context(), "UPDATE users SET locale = $1", locale); err != nil {
			t.Fatal(err)
		}
		sample := teacher.want(200, "", "GET", "/api/questions/sample", "").Body.String()
		v := parse[importView](t, teacher.want(200, "", "POST", course+"/questions/import", sample))
		if v.Format != "sheet" || len(v.Questions) != 6 || len(v.Problems) != 0 {
			t.Errorf("the sample in %s: %+v", locale, v)
		}
	}
}
