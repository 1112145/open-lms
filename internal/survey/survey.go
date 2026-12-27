// Package survey checks surveys and sums up what people answered.
package survey

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Type string

const (
	Rating   Type = "rating"
	Single   Type = "single"
	Multiple Type = "multiple"
	Text     Type = "text"
)

// best is the highest rating. The lowest is 1.
const best = 5

type Question struct {
	// ID stays when the question is changed, so that earlier answers still belong to it. It is
	// 0 for a new question.
	ID     int64  `json:"id"`
	Type   Type   `json:"type"`
	Prompt string `json:"prompt"`
	// Options are only there for the types that offer a choice.
	Options  []string `json:"options"`
	Required bool     `json:"required"`
}

// Settings are a survey as its author writes it and as people see it.
type Settings struct {
	Anonymous bool       `json:"anonymous"`
	Questions []Question `json:"questions"`
}

var ErrInvalid = errors.New("the survey is incomplete")

func validText(s string, max int) bool {
	return s != "" && utf8.RuneCountInString(s) <= max && !strings.Contains(s, "\x00")
}

// Clean trims texts, checks everything and gives new questions an ID.
func (s Settings) Clean() (Settings, error) {
	out := Settings{Anonymous: s.Anonymous, Questions: []Question{}}
	if len(s.Questions) > 50 {
		return out, ErrInvalid
	}
	used := map[int64]bool{}
	for _, q := range s.Questions {
		q.Prompt = strings.TrimSpace(q.Prompt)
		ok := validText(q.Prompt, 1000) && q.ID >= 0 && !used[q.ID]
		options := []string{}
		switch q.Type {
		case Single, Multiple:
			for _, o := range q.Options {
				if o = strings.TrimSpace(o); o == "" {
					continue
				}
				// Answers are counted by their text.
				ok = ok && validText(o, 500) && !slices.Contains(options, o)
				options = append(options, o)
			}
			ok = ok && len(options) >= 2 && len(options) <= 30
		case Rating, Text:
		default:
			ok = false
		}
		if !ok {
			return out, ErrInvalid
		}
		q.Options = options
		for q.ID == 0 || used[q.ID] {
			// Random, so that the ID of a deleted question does not come back.
			q.ID = 1 + rand.Int64N(math.MaxInt32)
		}
		used[q.ID] = true
		out.Questions = append(out.Questions, q)
	}
	return out, nil
}

// Answers has what someone answered to each question: one text, the chosen options, or a rating
// as a number. Questions without an answer are missing.
type Answers map[int64][]string

// Check returns the answers without surrounding spaces, and whether they fit the survey.
func (s Settings) Check(in Answers) (Answers, bool) {
	out := Answers{}
	for _, q := range s.Questions {
		for _, v := range in[q.ID] {
			v = strings.TrimSpace(v)
			ok := true
			switch q.Type {
			case Rating:
				n, err := strconv.Atoi(v)
				ok = err == nil && n >= 1 && n <= best && strconv.Itoa(n) == v
			case Single, Multiple:
				ok = slices.Contains(q.Options, v) && !slices.Contains(out[q.ID], v)
			case Text:
				if v == "" {
					continue
				}
				ok = validText(v, 5000)
			}
			if !ok || len(out[q.ID]) > 0 && q.Type != Multiple {
				return nil, false
			}
			out[q.ID] = append(out[q.ID], v)
		}
		if q.Required && len(out[q.ID]) == 0 {
			return nil, false
		}
	}
	for id := range in {
		// Otherwise the survey has changed since the page was opened.
		if !slices.ContainsFunc(s.Questions, func(q Question) bool { return q.ID == id }) {
			return nil, false
		}
	}
	return out, true
}

// Response is what one person answered.
type Response struct {
	// Name and SubmittedAt are missing when the survey was anonymous.
	Name        string
	SubmittedAt *time.Time
	Answers     Answers
}

// maxTexts is how many written answers a result has.
const maxTexts = 50

type Count struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type Written struct {
	Text        string     `json:"text"`
	Name        string     `json:"name"`
	SubmittedAt *time.Time `json:"submitted_at"`
}

// Result sums up the answers to one question.
type Result struct {
	ID     int64  `json:"id"`
	Type   Type   `json:"type"`
	Prompt string `json:"prompt"`
	// Answered is how many people answered it.
	Answered int `json:"answered"`
	// Average is the average rating, or null without any.
	Average *float64 `json:"average"`
	// Counts says how often each rating or option was chosen, with the best rating first.
	// Options that have since been removed from the survey come last.
	Counts []Count `json:"counts"`
	// Texts are written answers, but not all of them when there are many.
	Texts []Written `json:"texts"`

	sum int
}

// Results starts with no answers.
func (s Settings) Results() []Result {
	out := []Result{}
	for _, q := range s.Questions {
		r := Result{ID: q.ID, Type: q.Type, Prompt: q.Prompt, Counts: []Count{}, Texts: []Written{}}
		if q.Type == Rating {
			for n := best; n >= 1; n-- {
				r.Counts = append(r.Counts, Count{Value: strconv.Itoa(n)})
			}
		}
		for _, o := range q.Options {
			r.Counts = append(r.Counts, Count{Value: o})
		}
		out = append(out, r)
	}
	return out
}

// Add counts one more response.
func (r *Result) Add(a Response) {
	values := a.Answers[r.ID]
	if len(values) == 0 {
		return
	}
	if r.Type == Text {
		r.Answered++
		if len(r.Texts) < maxTexts {
			r.Texts = append(r.Texts, Written{values[0], a.Name, a.SubmittedAt})
		}
		return
	}
	if r.Type == Rating {
		n, err := strconv.Atoi(values[0])
		if err != nil {
			// The question had another type before.
			return
		}
		r.sum += n
		average := float64(r.sum) / float64(r.Answered+1)
		r.Average = &average
	}
	r.Answered++
	for _, v := range values {
		i := slices.IndexFunc(r.Counts, func(c Count) bool { return c.Value == v })
		if i < 0 {
			i = len(r.Counts)
			r.Counts = append(r.Counts, Count{Value: v})
		}
		r.Counts[i].Count++
	}
}
