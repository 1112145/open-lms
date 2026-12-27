// Package quiz checks, presents and grades quiz questions.
package quiz

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type Type string

const (
	Single    Type = "single"
	Multiple  Type = "multiple"
	TrueFalse Type = "true_false"
	Gap       Type = "gap"
	Match     Type = "match"
	Order     Type = "order"
)

// Blank marks a gap in the text of a question.
const Blank = "___"

// Question includes the correct answers and must never be sent to learners.
type Question struct {
	Type   Type   `json:"type"`
	Prompt string `json:"prompt"`
	// Options are the choices, the left side of a match, or the items in their correct order.
	Options []string `json:"options,omitempty"`
	// Correct holds positions in Options. For true or false it is 0 for true and 1 for false.
	Correct []int `json:"correct,omitempty"`
	// Matches has the right side for each option.
	Matches []string `json:"matches,omitempty"`
	// Accepted has the accepted answers for each gap.
	Accepted [][]string `json:"accepted,omitempty"`
}

// MaxQuestions is the size of a question bank and of a quiz.
const MaxQuestions = 2000

// A Problem says what is wrong with a question. The frontend translates the code.
type Problem string

func (p Problem) Error() string { return string(p) }

const (
	BadType    Problem = "question_type"
	BadPrompt  Problem = "question_prompt"
	BadCount   Problem = "question_count"
	BadAnswer  Problem = "question_answer"
	SameAnswer Problem = "question_same"
	NoCorrect  Problem = "question_correct"
	OneCorrect Problem = "question_one_correct"
	BadGaps    Problem = "question_gaps"
)

// Clean trims texts, removes fields that the type does not use and checks the rest. The error
// is a Problem.
func (q Question) Clean() (Question, error) {
	out := Question{Type: q.Type, Prompt: strings.TrimSpace(q.Prompt)}
	var err error
	check := func(ok bool, p Problem) {
		if !ok && err == nil {
			err = p
		}
	}
	texts := func(in []string) []string {
		var list []string
		for _, s := range in {
			s = strings.TrimSpace(s)
			check(validText(s, 1000), BadAnswer)
			list = append(list, s)
		}
		return list
	}
	options := func(in []string) []string {
		check(len(in) >= 2 && len(in) <= 20, BadCount)
		return texts(in)
	}
	distinct := func(list []string) {
		seen := map[string]bool{}
		for _, s := range list {
			check(!seen[normalize(s)], SameAnswer)
			seen[normalize(s)] = true
		}
	}
	check(validText(out.Prompt, 5000), BadPrompt)
	switch q.Type {
	case Single, Multiple:
		out.Options = options(q.Options)
		out.Correct = q.Correct
	case TrueFalse:
		out.Correct = q.Correct
	case Gap:
		check(len(q.Accepted) == strings.Count(out.Prompt, Blank) && len(q.Accepted) > 0, BadGaps)
		for _, a := range q.Accepted {
			check(len(a) > 0 && len(a) <= 20, BadGaps)
			out.Accepted = append(out.Accepted, texts(a))
		}
	case Match:
		out.Options, out.Matches = options(q.Options), options(q.Matches)
		check(len(out.Options) == len(out.Matches), BadCount)
		// Two equal texts could not be told apart, and one of them would be marked wrong.
		distinct(out.Options)
		distinct(out.Matches)
	case Order:
		out.Options = options(q.Options)
		distinct(out.Options)
	default:
		return Question{}, BadType
	}
	if q.Type == Single || q.Type == Multiple || q.Type == TrueFalse {
		n := len(out.Options)
		if q.Type == TrueFalse {
			n = 2
		}
		out.Correct = slices.Clone(out.Correct)
		slices.Sort(out.Correct)
		out.Correct = slices.Compact(out.Correct)
		check(len(out.Correct) > 0 && out.Correct[0] >= 0 && out.Correct[len(out.Correct)-1] < n, NoCorrect)
		check(q.Type == Multiple || len(out.Correct) == 1, OneCorrect)
	}
	if err != nil {
		return Question{}, err
	}
	return out, nil
}

func validText(s string, max int) bool {
	return s != "" && utf8.RuneCountInString(s) <= max && !strings.Contains(s, "\x00")
}

// Settings are what an instructor chooses for a quiz.
type Settings struct {
	QuestionIDs []int64 `json:"question_ids"`
	// Draw asks this many questions, picked at random. 0 asks all of them.
	Draw    int  `json:"draw"`
	Shuffle bool `json:"shuffle"`
	// TimeLimit is in minutes. 0 means no limit, as it does for MaxAttempts.
	TimeLimit   int `json:"time_limit"`
	MaxAttempts int `json:"max_attempts"`
	// PassScore is a percentage.
	PassScore   int  `json:"pass_score"`
	ShowAnswers bool `json:"show_answers"`
}

func (s Settings) Valid() bool {
	ids := slices.Clone(s.QuestionIDs)
	slices.Sort(ids)
	return len(ids) <= MaxQuestions && len(slices.Compact(ids)) == len(s.QuestionIDs) &&
		s.Draw >= 0 && s.Draw <= 500 && s.TimeLimit >= 0 && s.TimeLimit <= 24*60 &&
		s.MaxAttempts >= 0 && s.MaxAttempts <= 100 && s.PassScore >= 0 && s.PassScore <= 100
}

// Published is a quiz with its own copy of the questions.
type Published struct {
	Settings
	Questions []Question `json:"questions"`
}

// Count is how many questions each learner gets.
func (p Published) Count() int {
	if p.Draw > 0 {
		return min(p.Draw, len(p.Questions))
	}
	return len(p.Questions)
}

// Paper is what one learner gets in one attempt.
type Paper struct {
	PassScore   int             `json:"pass_score"`
	ShowAnswers bool            `json:"show_answers"`
	Questions   []PaperQuestion `json:"questions"`
}

type PaperQuestion struct {
	Question
	// Shown maps each position on the screen to a position in Options, or in Matches for a match.
	Shown []int `json:"shown,omitempty"`
}

func (p Published) NewPaper() Paper {
	paper := Paper{PassScore: p.PassScore, ShowAnswers: p.ShowAnswers}
	picked := rand.Perm(len(p.Questions))[:p.Count()]
	if !p.Shuffle {
		slices.Sort(picked)
	}
	for _, i := range picked {
		q := PaperQuestion{Question: p.Questions[i]}
		switch q.Type {
		case Single, Multiple:
			if p.Shuffle {
				q.Shown = rand.Perm(len(q.Options))
			} else {
				q.Shown = inOrder(len(q.Options))
			}
		case Match, Order:
			// Always mixed, because the stored order is the answer.
			for q.Shown = rand.Perm(len(q.Options)); slices.IsSorted(q.Shown); {
				q.Shown = rand.Perm(len(q.Options))
			}
		}
		paper.Questions = append(paper.Questions, q)
	}
	return paper
}

func inOrder(n int) []int {
	list := make([]int, n)
	for i := range list {
		list[i] = i
	}
	return list
}

// View is a question as learners see it, without the answers.
type View struct {
	Type    Type     `json:"type"`
	Prompt  string   `json:"prompt"`
	Options []string `json:"options"`
	Matches []string `json:"matches"`
}

func (p Paper) View() []View {
	out := []View{}
	for _, q := range p.Questions {
		v := View{q.Type, q.Prompt, []string{}, []string{}}
		switch q.Type {
		case Single, Multiple, Order:
			for _, i := range q.Shown {
				v.Options = append(v.Options, q.Options[i])
			}
		case Match:
			v.Options = q.Options
			for _, i := range q.Shown {
				v.Matches = append(v.Matches, q.Matches[i])
			}
		}
		out = append(out, v)
	}
	return out
}

// Answer uses positions as they were shown.
type Answer struct {
	// Choices are the chosen options. For a match it has the chosen right side for each left
	// side, or -1. For an order it has the options in the order the learner gave them.
	Choices []int `json:"choices"`
	// Texts are the answers to the gaps.
	Texts []string `json:"texts"`
}

// ValidAnswers keeps answers small. Wrong positions are harmless and simply count as wrong.
func (p Paper) ValidAnswers(answers []Answer) bool {
	if len(answers) > len(p.Questions) {
		return false
	}
	for _, a := range answers {
		if len(a.Choices) > 20 || len(a.Texts) > 100 {
			return false
		}
		for _, t := range a.Texts {
			if utf8.RuneCountInString(t) > 1000 || strings.Contains(t, "\x00") {
				return false
			}
		}
	}
	return true
}

func normalize(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFC.String(s)), " "))
}

// points is between 0 and 1. Gaps and matches give part of a point for each correct part.
func (q PaperQuestion) points(a Answer) float64 {
	right := 0
	switch q.Type {
	case Single, Multiple, TrueFalse:
		var chosen []int
		for _, c := range a.Choices {
			if q.Type != TrueFalse {
				if c < 0 || c >= len(q.Shown) {
					return 0
				}
				c = q.Shown[c]
			}
			chosen = append(chosen, c)
		}
		slices.Sort(chosen)
		if slices.Equal(slices.Compact(chosen), q.Correct) {
			return 1
		}
		return 0
	case Order:
		if len(a.Choices) != len(q.Options) {
			return 0
		}
		for i, c := range a.Choices {
			if c < 0 || c >= len(q.Shown) || q.Shown[c] != i {
				return 0
			}
		}
		return 1
	case Match:
		for i := range q.Options {
			if i < len(a.Choices) && a.Choices[i] >= 0 && a.Choices[i] < len(q.Shown) && q.Shown[a.Choices[i]] == i {
				right++
			}
		}
		return float64(right) / float64(len(q.Options))
	case Gap:
		for i, accepted := range q.Accepted {
			if i < len(a.Texts) && slices.ContainsFunc(accepted, func(s string) bool { return normalize(s) == normalize(a.Texts[i]) }) {
				right++
			}
		}
		return float64(right) / float64(len(q.Accepted))
	}
	return 0
}

// Grade returns the score as a whole percentage. It rounds down, so nobody passes with less
// than the required score, and 100 always means that everything was right.
func (p Paper) Grade(answers []Answer) (score int, passed bool) {
	total := 0.0
	for i, q := range p.Questions {
		if i < len(answers) {
			total += q.points(answers[i])
		}
	}
	score = int(math.Floor(100*total/float64(len(p.Questions)) + 1e-9))
	return score, score >= p.PassScore
}

// Review shows a learner how one question went.
type Review struct {
	// Points is a percentage.
	Points int `json:"points"`
	// Solution describes the correct answer in words.
	Solution []string `json:"solution"`
}

func (p Paper) Review(answers []Answer) []Review {
	out := []Review{}
	for i, q := range p.Questions {
		r := Review{Solution: []string{}}
		if i < len(answers) {
			r.Points = int(math.Floor(100*q.points(answers[i]) + 1e-9))
		}
		switch q.Type {
		case Single, Multiple:
			for _, c := range q.Correct {
				r.Solution = append(r.Solution, q.Options[c])
			}
		case TrueFalse:
			// The frontend translates these two words.
			r.Solution = append(r.Solution, []string{"true", "false"}[q.Correct[0]])
		case Order:
			r.Solution = q.Options
		case Match:
			for j := range q.Options {
				r.Solution = append(r.Solution, fmt.Sprintf("%s: %s", q.Options[j], q.Matches[j]))
			}
		case Gap:
			for _, a := range q.Accepted {
				r.Solution = append(r.Solution, a[0])
			}
		}
		out = append(out, r)
	}
	return out
}
