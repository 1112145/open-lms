// Package quizfile reads quiz questions from Excel, CSV, Aiken and GIFT files.
package quizfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/1112145/open-lms/internal/quiz"
	"github.com/1112145/open-lms/internal/sheet"
)

// Problems that only files can have.
const (
	unknownCorrect quiz.Problem = "question_unknown_correct"
	onePart        quiz.Problem = "question_pair"
	twice          quiz.Problem = "question_twice"
	noAnswerLine   quiz.Problem = "question_answer_line"
	badLetters     quiz.Problem = "question_letters"
	badBraces      quiz.Problem = "question_braces"
	noAnswers      quiz.Problem = "question_no_answers"
	openQuestion   quiz.Problem = "question_open"
	numberRange    quiz.Problem = "question_number"
	wildcard       quiz.Problem = "question_wildcard"
	picture        quiz.Problem = "question_picture"
)

// Found is a complete question in a file.
type Found struct {
	// Row is the row of a sheet or the line of a text, counted from 1.
	Row int
	quiz.Question
}

type Problem struct {
	Row int `json:"row"`
	// Prompt helps to find the question. It is shortened.
	Prompt string       `json:"prompt"`
	Error  quiz.Problem `json:"error"`
	// Value is the part of the question with the problem, if one part is to blame.
	Value string `json:"value"`
}

type File struct {
	// Format is "sheet", "aiken" or "gift".
	Format    string
	Questions []Found
	Problems  []Problem

	seen map[string]bool
	max  int
}

var (
	// ErrNone means that the file could be read but has no questions.
	ErrNone = errors.New("the file has no questions")
	ErrMany = errors.New("the file has too many questions")
)

// fault is a problem with a certain part of a question.
type fault struct {
	quiz.Problem
	value string
}

// Read finds out the format by itself. An error besides ErrNone and ErrMany means that the file
// is no table and no text.
func Read(b []byte, max int) (File, error) {
	if sheet.IsExcel(b) {
		return readTable(b, max)
	}
	b, err := sheet.Text(b)
	if err != nil {
		return File{}, err
	}
	// The titles tell whether this is a table, because any text can be read as one.
	if start, err := sheet.Read(firstLines(b, headerRows), headerRows); err == nil {
		if _, at := findColumns(start); at >= 0 {
			return readTable(b, max)
		}
	}
	lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(norm.NFC.String(string(b))), "\n")
	f := File{max: max}
	switch {
	case slices.ContainsFunc(lines, func(l string) bool {
		return strings.Contains(l, ":") && aikenAnswer.MatchString(strings.TrimSpace(l))
	}):
		f.Format = "aiken"
		f.readAiken(lines)
	case bytes.IndexByte(b, '{') >= 0:
		f.Format = "gift"
		f.readGIFT(lines)
	}
	return f.done()
}

func firstLines(b []byte, n int) []byte {
	end := 0
	for range n {
		i := bytes.IndexByte(b[end:], '\n')
		if i < 0 {
			return b
		}
		end += i + 1
	}
	return b[:end]
}

func (f *File) full() bool { return len(f.Questions)+len(f.Problems) > f.max }

func (f *File) done() (File, error) {
	if f.full() {
		return File{}, ErrMany
	}
	if len(f.Questions)+len(f.Problems) == 0 {
		return File{}, ErrNone
	}
	return *f, nil
}

var underscores = regexp.MustCompile(`_{3,}`)

// maxText is far more than the texts of a question may have. Without it, a strange file could
// keep the server busy for a while.
const maxText = 200_000

// add checks a question that was read. The error says why it could not be read.
func (f *File) add(row int, q quiz.Question, err error) {
	if len(q.Prompt) > maxText {
		q, err = quiz.Question{Prompt: q.Prompt[:1000]}, quiz.BadPrompt
	}
	if q.Type == quiz.Gap {
		q.Prompt = underscores.ReplaceAllString(q.Prompt, quiz.Blank)
	}
	for _, list := range append(slices.Clone(q.Accepted), q.Options, q.Matches) {
		for i := range list {
			// Answers are edited in fields that have one line.
			list[i] = strings.Join(strings.Fields(list[i]), " ")
		}
	}
	prompt := q.Prompt
	if strings.TrimSpace(prompt) == "" {
		err = quiz.BadPrompt
	}
	if err == nil {
		q, err = q.Clean()
	}
	if err == nil {
		// The list of a file is short enough to compare the questions by their contents.
		key, _ := json.Marshal(q)
		if f.seen[string(key)] {
			err = twice
		} else {
			if f.seen == nil {
				f.seen = map[string]bool{}
			}
			f.seen[string(key)] = true
		}
	}
	if err == nil {
		f.Questions = append(f.Questions, Found{row, q})
		return
	}
	p := Problem{Row: row, Prompt: shorten(prompt)}
	var part fault
	if errors.As(err, &part) {
		p.Error, p.Value = part.Problem, shorten(part.value)
	} else {
		errors.As(err, &p.Error)
	}
	f.Problems = append(f.Problems, p)
}

func shorten(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 100 {
		return string(r[:99]) + "…"
	}
	return s
}

// normal makes titles and answers comparable.
func normal(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFC.String(s)), " "))
}

var labelAndText = regexp.MustCompile(`^\s*([A-Za-z]|[0-9]{1,2})[.)]\s+\S`)

// references finds the options that a text such as "A, C", "AC", "B. Yes" or "2" stands for, or
// the text of an option itself. labels has the letter or number of each option.
func references(s string, labels, options []string) ([]int, error) {
	if strings.TrimSpace(s) == "" {
		return nil, quiz.NoCorrect
	}
	find := func(list, parts []string) (out []int, ok bool) {
		for _, part := range parts {
			if part = normal(part); part == "" {
				continue
			}
			i := slices.IndexFunc(list, func(s string) bool { return normal(s) == part })
			if i < 0 {
				return nil, false
			}
			out = append(out, i)
		}
		return out, len(out) > 0
	}
	noWord := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }
	if m := labelAndText.FindStringSubmatch(s); m != nil {
		if out, ok := find(labels, m[1:]); ok {
			return out, nil
		}
	}
	if out, ok := find(labels, strings.FieldsFunc(s, noWord)); ok {
		return out, nil
	}
	if out, ok := find(options, []string{s}); ok {
		return out, nil
	}
	if out, ok := find(options, strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == '\n' })); ok {
		return out, nil
	}
	if s == strings.ToUpper(s) {
		if out, ok := find(labels, strings.Split(s, "")); ok {
			return out, nil
		}
	}
	return nil, fault{unknownCorrect, s}
}
