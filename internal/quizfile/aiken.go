package quizfile

import (
	"regexp"
	"strings"

	"github.com/1112145/open-lms/internal/quiz"
)

var (
	aikenOption = regexp.MustCompile(`^([A-Za-z])[.)](\s*)(.+)$`)
	aikenAnswer = regexp.MustCompile(`(?i)^(?:answer|đáp án|đáp án đúng)\s*:\s*(.*)$`)
)

type aikenQuestion struct {
	row    int
	prompt []string
	labels []string
	// options has the lines of each option.
	options [][]string
	// more has the lines after the last option. They belong to it, unless the next question
	// starts there because the line with the correct answer is missing.
	more    []string
	moreRow int
	err     error
}

func (q *aikenQuestion) option(letter, text string) {
	q.extend()
	q.labels, q.options = append(q.labels, letter), append(q.options, []string{text})
}

func (q *aikenQuestion) extend() {
	if n := len(q.options); n > 0 {
		q.options[n-1] = append(q.options[n-1], q.more...)
	}
	q.more = nil
}

// readAiken reads questions that look like this. More than one letter may be correct.
//
//	What is the capital of Vietnam?
//	A. Huế
//	B. Hà Nội
//	ANSWER: B
func (f *File) readAiken(lines []string) {
	var q aikenQuestion
	finish := func(correct string, err error) {
		q.extend()
		out := quiz.Question{Type: quiz.Single, Prompt: strings.Join(q.prompt, "\n")}
		for _, o := range q.options {
			out.Options = append(out.Options, strings.Join(o, " "))
		}
		if q.err != nil {
			err = q.err
		}
		if err == nil {
			out.Correct, err = references(correct, q.labels, nil)
		}
		if len(out.Correct) > 1 {
			out.Type = quiz.Multiple
		}
		f.add(q.row, out, err)
		q = aikenQuestion{}
	}
	empty := false
	for i, line := range lines {
		if f.full() {
			return
		}
		row := i + 1
		if line = strings.TrimSpace(line); line == "" {
			empty = true
			continue
		}
		letter, text, spaced := "", "", false
		if m := aikenOption.FindStringSubmatch(line); m != nil {
			letter, text, spaced = m[1], m[3], m[2] != ""
		}
		lower := strings.ToLower(letter)
		answer := aikenAnswer.FindStringSubmatch(line)
		switch {
		case answer != nil:
			if q.row == 0 {
				q.row = row
			}
			finish(answer[1], nil)
		case q.row == 0:
			q.row, q.prompt = row, []string{line}
		case lower == string(rune('a'+len(q.options))):
			q.option(lower, text)
		case lower == "a":
			// The answers of another question start.
			start := aikenQuestion{row: row}
			if len(q.more) > 0 {
				start.row, start.prompt, q.more = q.moreRow, q.more, nil
			}
			start.option(lower, text)
			finish("", noAnswerLine)
			q = start
		case letter != lower && spaced:
			if q.err == nil {
				q.err = fault{badLetters, line}
			}
		case empty:
			finish("", q.missing())
			q.row, q.prompt = row, []string{line}
		case len(q.options) == 0:
			q.prompt = append(q.prompt, line)
		default:
			if len(q.more) == 0 {
				q.moreRow = row
			}
			q.more = append(q.more, line)
		}
		empty = false
	}
	if q.row != 0 {
		finish("", q.missing())
	}
}

// missing says what a question lacks that ends without the line with the correct answer.
func (q *aikenQuestion) missing() error {
	if len(q.options) == 0 {
		return noAnswers
	}
	return noAnswerLine
}
