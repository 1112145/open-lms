package quizfile

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/1112145/open-lms/internal/quiz"
)

// Characters after a backslash are no syntax. Until the parts of a question are known, they are
// replaced by code points that Unicode keeps free for such uses, and so is the place of the answers.
const (
	escapable = "~=#{}:"
	hidden    = '\uFDD0'
	newline   = '\uFDDE'
	gap       = '\uFDDF'
)

var (
	giftFormat = regexp.MustCompile(`^\[(html|moodle|plain|markdown)\]`)
	giftWeight = regexp.MustCompile(`^%(-?[0-9]{1,3}(?:\.[0-9]*)?)%`)
	giftMarker = regexp.MustCompile(`[~=]`)
	// Moodle shows tags in texts of its own format too, and does not mark that format.
	giftHTML = regexp.MustCompile(`(?i)</?(?:p|br|b|i|u|em|strong|span|div|su[bp]|[uo]l|li|img|a|font|h[1-6]|table|tr|td)\b[^<>]*>|&(?:nbsp|amp|lt|gt|quot|#[0-9]+);`)
)

// readGIFT reads the format of Moodle. An empty line ends a question.
func (f *File) readGIFT(lines []string) {
	var block []string
	first := 0
	for i, line := range append(slices.Clone(lines), "") {
		if f.full() {
			return
		}
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "//"), strings.HasPrefix(line, "$CATEGORY:"):
		case line != "":
			if len(block) == 0 {
				first = i + 1
			}
			block = append(block, line)
		case len(block) > 0:
			q, err := giftQuestion(strings.Join(block, "\n"))
			f.add(first, q, err)
			block = nil
		}
	}
}

func hide(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		switch at := strings.IndexByte(escapable, s[i+1]); {
		case at >= 0:
			b.WriteRune(hidden + rune(at))
		case s[i+1] == 'n':
			b.WriteRune(newline)
		case s[i+1] == '\\':
			b.WriteByte('\\')
		default:
			b.WriteByte('\\')
			continue
		}
		i++
	}
	return b.String()
}

func reveal(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == newline:
			return '\n'
		case r >= hidden && r < hidden+rune(len(escapable)):
			return rune(escapable[r-hidden])
		}
		return r
	}, s)
}

// giftText reads the texts of one question. Each may have a format in front, and answers
// otherwise have the format of the question.
type giftText struct {
	format string
	err    error
}

func (g *giftText) read(s string) string {
	s = strings.TrimSpace(s)
	format := g.format
	if m := giftFormat.FindStringSubmatch(s); m != nil {
		s, format = s[len(m[0]):], m[1]
	}
	s = reveal(s)
	if format == "html" || (format == "" || format == "moodle") && giftHTML.MatchString(s) {
		var ok bool
		if s, ok = plain(s); !ok && g.err == nil {
			g.err = picture
		}
	}
	return strings.TrimSpace(s)
}

func giftQuestion(s string) (quiz.Question, error) {
	if len(s) > maxText {
		return quiz.Question{Prompt: s[:1000]}, quiz.BadPrompt
	}
	s = hide(s)
	if rest, ok := strings.CutPrefix(s, "::"); ok {
		if _, after, ok := strings.Cut(rest, "::"); ok {
			rest = after
		}
		s = strings.TrimSpace(rest)
	}
	open, end := strings.IndexByte(s, '{'), strings.IndexByte(s, '}')
	if open < 0 && end < 0 {
		return quiz.Question{Prompt: new(giftText).read(s)}, noAnswers
	}
	if open < 0 || end < open || strings.Count(s, "{") > 1 || strings.Count(s, "}") > 1 {
		return quiz.Question{Prompt: reveal(s)}, badBraces
	}
	var text giftText
	if m := giftFormat.FindStringSubmatch(s); m != nil {
		text.format = m[1]
	}
	q := quiz.Question{Prompt: text.read(s[:open] + string(gap) + s[end+1:])}
	answers := s[open+1 : end]
	// The general feedback, which learners would see after answering, has no place here.
	if i := strings.LastIndex(answers, "####"); i >= 0 {
		answers = answers[:i]
	}
	err := giftAnswers(&q, strings.TrimSpace(answers), &text)
	if before, ok := strings.CutSuffix(q.Prompt, string(gap)); ok {
		q.Prompt = strings.TrimSpace(before)
		if q.Type == quiz.Gap && !strings.Contains(q.Prompt, quiz.Blank) {
			q.Prompt += " " + quiz.Blank
		}
	}
	q.Prompt = strings.ReplaceAll(q.Prompt, string(gap), quiz.Blank)
	if text.err != nil {
		err = text.err
	}
	return q, err
}

// giftAnswer is one answer with its share of the points, which is 100 for a correct answer.
type giftAnswer struct {
	text   string
	weight float64
	// marked tells answers after "=" from those after "~".
	marked bool
}

func splitAnswers(s string, text *giftText) []giftAnswer {
	var out []giftAnswer
	add := func(marker, s string) {
		a := giftAnswer{marked: marker == "="}
		if a.marked {
			a.weight = 100
		}
		if s = strings.TrimSpace(s); s == "" {
			return
		}
		if m := giftWeight.FindStringSubmatch(s); m != nil {
			a.weight, _ = strconv.ParseFloat(m[1], 64)
			s = s[len(m[0]):]
		}
		s, _, _ = strings.Cut(s, "#")
		a.text = text.read(s)
		out = append(out, a)
	}
	marker, start := "", 0
	for _, at := range giftMarker.FindAllStringIndex(s, -1) {
		add(marker, s[start:at[0]])
		marker, start = s[at[0]:at[1]], at[1]
	}
	add(marker, s[start:])
	return out
}

func giftAnswers(q *quiz.Question, s string, text *giftText) error {
	truth, _, _ := strings.Cut(s, "#")
	switch truth = strings.ToUpper(strings.TrimSpace(truth)); {
	case s == "":
		return openQuestion
	case s[0] == '#':
		q.Type = quiz.Gap
		return giftNumbers(q, s[1:])
	case strings.Contains(s, "~"):
		q.Type = quiz.Single
		answers := splitAnswers(s, text)
		one := slices.ContainsFunc(answers, func(a giftAnswer) bool { return a.marked })
		for i, a := range answers {
			q.Options = append(q.Options, a.text)
			// Part of the points cannot be given here, so only the best answer is correct when
			// there is one. Without one, all answers with points are needed together.
			if a.marked && a.weight == 100 || !one && a.weight > 0 {
				q.Correct = append(q.Correct, i)
			}
		}
		if !one || len(q.Correct) > 1 {
			q.Type = quiz.Multiple
		}
	case strings.Contains(s, "=") && strings.Contains(s, "->"):
		q.Type = quiz.Match
		for _, pair := range strings.Split(s, "=") {
			if strings.TrimSpace(pair) == "" {
				continue
			}
			left, right, _ := strings.Cut(pair, "->")
			left, right = text.read(left), text.read(right)
			if left == "" || right == "" {
				return fault{onePart, reveal(pair)}
			}
			q.Options, q.Matches = append(q.Options, left), append(q.Matches, right)
		}
	case truth == "T", truth == "TRUE":
		q.Type, q.Correct = quiz.TrueFalse, []int{0}
	case truth == "F", truth == "FALSE":
		q.Type, q.Correct = quiz.TrueFalse, []int{1}
	default:
		q.Type = quiz.Gap
		var accepted []string
		for _, a := range splitAnswers("="+strings.TrimPrefix(s, "="), text) {
			if a.weight < 100 {
				continue
			}
			if strings.Contains(a.text, "*") {
				return fault{wildcard, a.text}
			}
			accepted = append(accepted, a.text)
		}
		if len(accepted) == 0 {
			return quiz.NoCorrect
		}
		q.Accepted = [][]string{accepted}
	}
	return nil
}

// giftNumbers accepts exact numbers, but no ranges such as 3.1..3.2 or 3.14:0.01.
func giftNumbers(q *quiz.Question, s string) error {
	s, _, _ = strings.Cut(s, "~")
	var accepted []string
	for _, a := range splitAnswers("="+strings.TrimPrefix(strings.TrimSpace(s), "="), new(giftText)) {
		if a.weight < 100 {
			continue
		}
		number, tolerance, _ := strings.Cut(a.text, ":")
		if from, to, ok := strings.Cut(number, ".."); ok && strings.TrimSpace(from) == strings.TrimSpace(to) {
			number = from
		}
		number = strings.TrimSpace(number)
		allowed, err := strconv.ParseFloat("0"+strings.TrimSpace(tolerance), 64)
		if _, bad := strconv.ParseFloat(number, 64); bad != nil || err != nil || allowed != 0 {
			return fault{numberRange, a.text}
		}
		accepted = append(accepted, number)
		if strings.Contains(number, ".") {
			accepted = append(accepted, strings.Replace(number, ".", ",", 1))
		}
	}
	if len(accepted) == 0 {
		return quiz.NoCorrect
	}
	q.Accepted = [][]string{accepted}
	return nil
}

var (
	spaces    = regexp.MustCompile(`[\s\x{a0}]+`)
	raised    = strings.NewReplacer("0", "⁰", "1", "¹", "2", "²", "3", "³", "4", "⁴", "5", "⁵", "6", "⁶", "7", "⁷", "8", "⁸", "9", "⁹", "+", "⁺", "-", "⁻")
	lowered   = strings.NewReplacer("0", "₀", "1", "₁", "2", "₂", "3", "₃", "4", "₄", "5", "₅", "6", "₆", "7", "₇", "8", "₈", "9", "₉", "+", "₊", "-", "₋")
	extraLine = regexp.MustCompile(` *\n[ \n]*`)
)

// plain turns HTML into text. It reports false for pictures and other media, because the text
// would be of little use without them.
func plain(s string) (text string, ok bool) {
	var b strings.Builder
	ok = true
	var small *strings.Replacer
	skip := ""
	z := html.NewTokenizer(strings.NewReader(s))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return strings.TrimSpace(extraLine.ReplaceAllString(b.String(), "\n")), ok
		}
		name := ""
		if kind != html.TextToken && kind != html.CommentToken && kind != html.DoctypeToken {
			tag, _ := z.TagName()
			name = string(tag)
		}
		switch {
		case skip != "":
			if kind == html.EndTagToken && name == skip {
				skip = ""
			}
		case kind == html.TextToken:
			text := spaces.ReplaceAllString(string(z.Text()), " ")
			if small != nil {
				text = small.Replace(text)
			}
			b.WriteString(text)
		case name == "script" || name == "style":
			if kind == html.StartTagToken {
				skip = name
			}
		case name == "sup" || name == "sub":
			small = nil
			if kind == html.StartTagToken && name == "sup" {
				small = raised
			} else if kind == html.StartTagToken {
				small = lowered
			}
		case slices.Contains([]string{"img", "video", "audio", "object", "iframe", "svg"}, name):
			ok = false
		case slices.Contains([]string{"br", "p", "div", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "pre"}, name):
			b.WriteByte('\n')
		}
	}
}
