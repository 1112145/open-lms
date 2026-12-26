package quiz

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

var all = []Question{
	{Type: Single, Prompt: "1", Options: []string{"a", "b", "c"}, Correct: []int{1}},
	{Type: Multiple, Prompt: "2", Options: []string{"a", "b", "c"}, Correct: []int{0, 2}},
	{Type: TrueFalse, Prompt: "3", Correct: []int{1}},
	{Type: Gap, Prompt: "Hà ___ và ___", Accepted: [][]string{{"Nội"}, {"Huế", "Đà Nẵng"}}},
	{Type: Match, Prompt: "5", Options: []string{"a", "b"}, Matches: []string{"A", "B"}},
	{Type: Order, Prompt: "6", Options: []string{"x", "y", "z"}},
}

// solve answers a question correctly from what the learner sees.
func solve(q PaperQuestion) Answer {
	at := func(i int) int { return slices.Index(q.Shown, i) }
	var a Answer
	switch q.Type {
	case Single, Multiple:
		for _, c := range q.Correct {
			a.Choices = append(a.Choices, at(c))
		}
	case TrueFalse:
		a.Choices = q.Correct
	case Gap:
		a.Texts = []string{" NỘI ", "đà  nẵng"}
	case Match, Order:
		for i := range q.Options {
			a.Choices = append(a.Choices, at(i))
		}
	}
	return a
}

func TestGrade(t *testing.T) {
	for _, shuffle := range []bool{false, true} {
		for range 50 {
			p := Published{Settings: Settings{Shuffle: shuffle, PassScore: 100}, Questions: all}.NewPaper()
			var answers []Answer
			for _, q := range p.Questions {
				answers = append(answers, solve(q))
			}
			if score, passed := p.Grade(answers); score != 100 || !passed {
				t.Fatalf("correct answers scored %d", score)
			}
			if score, passed := p.Grade(answers[:5]); score != 83 || passed {
				t.Fatalf("5 of 6 scored %d", score)
			}
		}
	}
	p := Published{Questions: all}.NewPaper()
	if score, _ := p.Grade(nil); score != 0 {
		t.Errorf("no answers scored %d", score)
	}
	wrong := Answer{Choices: []int{-1, 99}, Texts: []string{"x"}}
	if score, _ := p.Grade([]Answer{wrong, wrong, wrong, wrong, wrong, wrong}); score != 0 {
		t.Errorf("wrong answers scored %d", score)
	}
	// Choosing everything must not count as a correct answer.
	if (PaperQuestion{Question: all[1], Shown: []int{0, 1, 2}}).points(Answer{Choices: []int{0, 1, 2}}) != 0 {
		t.Error("choosing every option scored a point")
	}
	if got := (PaperQuestion{Question: all[3]}).points(Answer{Texts: []string{"nội"}}); got != 0.5 {
		t.Errorf("half of the gaps: %v", got)
	}
}

func TestLearnersNeverSeeAnswers(t *testing.T) {
	for range 20 {
		p := Published{Questions: all}.NewPaper()
		b, err := json.Marshal(p.View())
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"correct", "accepted", "shown", "Nội"} {
			if strings.Contains(string(b), secret) {
				t.Errorf("the view contains %q: %s", secret, b)
			}
		}
		for _, q := range p.View() {
			if (q.Type == Order && slices.Equal(q.Options, []string{"x", "y", "z"})) || (q.Type == Match && q.Matches[0] == "A") {
				t.Error("the order gives the answer away")
			}
		}
	}
}

func TestDraw(t *testing.T) {
	p := Published{Settings: Settings{Draw: 2}, Questions: all}.NewPaper()
	if len(p.Questions) != 2 || p.Questions[0].Prompt == p.Questions[1].Prompt {
		t.Errorf("drew %+v", p.Questions)
	}
}

func TestClean(t *testing.T) {
	for _, q := range all {
		if _, err := q.Clean(); err != nil {
			t.Errorf("%s: %v", q.Type, err)
		}
	}
	for name, q := range map[string]Question{
		"no prompt":             {Type: TrueFalse, Correct: []int{0}},
		"no correct answer":     {Type: Single, Prompt: "?", Options: []string{"a", "b"}},
		"two correct":           {Type: Single, Prompt: "?", Options: []string{"a", "b"}, Correct: []int{0, 1}},
		"out of range":          {Type: Multiple, Prompt: "?", Options: []string{"a", "b"}, Correct: []int{2}},
		"empty option":          {Type: Single, Prompt: "?", Options: []string{"a", " "}, Correct: []int{0}},
		"gap without a mark":    {Type: Gap, Prompt: "?", Accepted: [][]string{{"a"}}},
		"gap without an answer": {Type: Gap, Prompt: "___", Accepted: [][]string{{}}},
		"equal items":           {Type: Order, Prompt: "?", Options: []string{"a", "A "}},
		"unequal sides":         {Type: Match, Prompt: "?", Options: []string{"a", "b"}, Matches: []string{"a", "b", "c"}},
		"unknown type":          {Type: "essay", Prompt: "?"},
	} {
		if _, err := q.Clean(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
