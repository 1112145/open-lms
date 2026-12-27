package survey

import (
	"encoding/json"
	"strings"
	"testing"
)

func question(id int64, typ Type, required bool, options ...string) Question {
	return Question{ID: id, Type: typ, Prompt: "Question", Options: options, Required: required}
}

func TestClean(t *testing.T) {
	s, err := Settings{Questions: []Question{
		{Type: Rating, Prompt: "  How was it? ", Options: []string{"unused"}},
		{ID: 7, Type: Single, Prompt: "Which?", Options: []string{" a ", "", "b"}},
		{Type: Text, Prompt: "Why?"},
	}}.Clean()
	if err != nil {
		t.Fatal(err)
	}
	q := s.Questions
	if q[0].Prompt != "How was it?" || len(q[0].Options) != 0 || strings.Join(q[1].Options, ",") != "a,b" {
		t.Errorf("not cleaned: %+v", q)
	}
	if q[1].ID != 7 || q[0].ID == 0 || q[2].ID == 0 || q[0].ID == q[2].ID {
		t.Errorf("unexpected IDs: %+v", q)
	}

	for name, wrong := range map[string]Question{
		"no prompt":     {Type: Text},
		"no type":       {Prompt: "x"},
		"one option":    question(0, Single, true, "a", " "),
		"equal options": question(0, Multiple, true, "a", "a "),
		"negative ID":   question(-1, Text, true),
	} {
		if _, err := (Settings{Questions: []Question{wrong}}).Clean(); err == nil {
			t.Errorf("%s should be refused", name)
		}
	}
	if _, err := (Settings{Questions: []Question{question(7, Text, true), question(7, Text, true)}}).Clean(); err == nil {
		t.Error("equal IDs should be refused")
	}
}

func TestCheck(t *testing.T) {
	s := Settings{Questions: []Question{
		question(1, Rating, true), question(2, Single, false, "a", "b"), question(3, Multiple, false, "a", "b", "c"), question(4, Text, false),
	}}
	for name, c := range map[string]struct{ in, want string }{
		"everything":          {`{"1":["4"],"2":["b"],"3":["c","a"],"4":[" fine "]}`, `{"1":["4"],"2":["b"],"3":["c","a"],"4":["fine"]}`},
		"only what is needed": {`{"1":["1"],"2":[],"4":["  "]}`, `{"1":["1"]}`},
		"nothing":             {`{}`, ``},
		"rating too high":     {`{"1":["6"]}`, ``},
		"rating with zeros":   {`{"1":["05"]}`, ``},
		"two ratings":         {`{"1":["4","5"]}`, ``},
		"unknown option":      {`{"1":["4"],"2":["c"]}`, ``},
		"two of a single":     {`{"1":["4"],"2":["a","b"]}`, ``},
		"the same twice":      {`{"1":["4"],"3":["a","a"]}`, ``},
		"unknown question":    {`{"1":["4"],"9":["a"]}`, ``},
		"too long":            {`{"1":["4"],"4":["` + strings.Repeat("x", 5001) + `"]}`, ``},
	} {
		var in Answers
		if err := json.Unmarshal([]byte(c.in), &in); err != nil {
			t.Fatal(err)
		}
		out, ok := s.Check(in)
		got := ""
		if ok {
			b, _ := json.Marshal(out)
			got = string(b)
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestResults(t *testing.T) {
	s := Settings{Questions: []Question{question(1, Rating, true), question(2, Multiple, false, "a", "b"), question(3, Text, false)}}
	results := s.Results()
	for _, a := range []Answers{
		{1: {"5"}, 2: {"a", "b"}, 3: {"Good"}},
		{1: {"4"}, 2: {"b", "old"}},
		{1: {"4"}, 9: {"deleted question"}},
		{1: {"text from before"}},
	} {
		for i := range results {
			results[i].Add(Response{Name: "An", Answers: a})
		}
	}
	b, _ := json.Marshal(results)
	var got []struct {
		Answered int
		Average  float64
		Counts   []Count
		Texts    []Written
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if r := got[0]; r.Answered != 3 || r.Average < 4.33 || r.Average > 4.34 || r.Counts[0] != (Count{"5", 1}) || r.Counts[1] != (Count{"4", 2}) || len(r.Counts) != 5 {
		t.Errorf("rating: %+v", r)
	}
	if r := got[1]; r.Answered != 2 || len(r.Counts) != 3 || r.Counts[0] != (Count{"a", 1}) || r.Counts[1] != (Count{"b", 2}) || r.Counts[2] != (Count{"old", 1}) {
		t.Errorf("choices: %+v", r)
	}
	if r := got[2]; r.Answered != 1 || len(r.Texts) != 1 || r.Texts[0].Text != "Good" || r.Texts[0].Name != "An" {
		t.Errorf("texts: %+v", r)
	}
}
