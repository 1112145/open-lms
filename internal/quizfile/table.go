package quizfile

import (
	"cmp"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/1112145/open-lms/internal/quiz"
	"github.com/1112145/open-lms/internal/sheet"
)

const (
	// headerRows is how many rows are searched for the column titles. The name of the test may
	// come before them.
	headerRows = 10
	maxColumns = 100
)

var (
	columnTitles = map[string]string{
		"question": "prompt", "question text": "prompt", "câu hỏi": "prompt", "nội dung": "prompt", "nội dung câu hỏi": "prompt",
		"type": "type", "question type": "type", "type of question": "type", "loại": "type", "loại câu hỏi": "type",
		"correct": "correct", "correct answer": "correct", "correct answers": "correct", "answer": "correct", "answers": "correct",
		"đáp án đúng": "correct", "đáp án": "correct", "câu trả lời đúng": "correct",
	}
	optionTitle = regexp.MustCompile(`^(?:(?:answer|option|choice|đáp án|phương án|lựa chọn|câu trả lời) ?)?([a-t]|1?[1-9]|10|20)$`)

	// Without a type, or with a name that people use for both kinds of choices, the number of
	// correct answers decides.
	typeNames = map[string]quiz.Type{
		"": "", "choice": "", "multiple choice": "", "trắc nghiệm": "", "nhiều lựa chọn": "",
		"single": quiz.Single, "single choice": quiz.Single, "one correct answer": quiz.Single,
		"một đáp án đúng": quiz.Single, "một đáp án": quiz.Single, "một lựa chọn": quiz.Single,
		"multiple": quiz.Multiple, "multiple answers": quiz.Multiple, "several correct answers": quiz.Multiple,
		"nhiều đáp án đúng": quiz.Multiple, "nhiều đáp án": quiz.Multiple,
		"true_false": quiz.TrueFalse, "true or false": quiz.TrueFalse, "true/false": quiz.TrueFalse,
		"đúng hoặc sai": quiz.TrueFalse, "đúng/sai": quiz.TrueFalse, "đúng sai": quiz.TrueFalse,
		"gap": quiz.Gap, "fill in the gaps": quiz.Gap, "fill in the blank": quiz.Gap, "fill in the blanks": quiz.Gap,
		"điền vào chỗ trống": quiz.Gap, "điền từ": quiz.Gap, "điền khuyết": quiz.Gap,
		"match": quiz.Match, "match pairs": quiz.Match, "matching": quiz.Match, "ghép cặp": quiz.Match, "ghép đôi": quiz.Match,
		"order": quiz.Order, "put in order": quiz.Order, "ordering": quiz.Order, "sắp xếp thứ tự": quiz.Order, "sắp xếp": quiz.Order,
	}
	truthNames = map[string]int{"true": 0, "t": 0, "đúng": 0, "đ": 0, "false": 1, "f": 1, "sai": 1, "s": 1}
)

type option struct {
	label  string
	column int
}

type columns struct {
	named   map[string]int
	options []option
}

// findColumns looks for the row with the column titles and returns its position, or -1.
func findColumns(rows [][]string) (columns, int) {
	for i, row := range rows[:min(len(rows), headerRows)] {
		c := columns{named: map[string]int{}}
		for j, title := range row[:min(len(row), maxColumns)] {
			title = strings.Trim(normal(title), "*: ")
			if m := optionTitle.FindStringSubmatch(title); m != nil {
				c.options = append(c.options, option{m[1], j})
			} else if name, ok := columnTitles[title]; ok {
				if _, ok := c.named[name]; !ok {
					c.named[name] = j
				}
			}
		}
		if _, ok := c.named["prompt"]; ok && len(c.named)+len(c.options) > 1 {
			// The letters give the order, not the places of the columns.
			slices.SortStableFunc(c.options, func(a, b option) int { return cmp.Compare(a.place(), b.place()) })
			return c, i
		}
	}
	return columns{}, -1
}

func (o option) place() int {
	if n, err := strconv.Atoi(o.label); err == nil {
		return n
	}
	return int(o.label[0]-'a') + 1
}

func readTable(b []byte, max int) (File, error) {
	rows, err := sheet.Read(b, max+headerRows)
	if errors.Is(err, sheet.ErrRows) {
		return File{}, ErrMany
	}
	if err != nil {
		return File{}, err
	}
	c, at := findColumns(rows)
	if at < 0 {
		return File{}, ErrNone
	}
	f := File{Format: "sheet", max: max}
	for i, row := range rows[at+1:] {
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		q, err := c.question(row)
		f.add(at+i+2, q, err)
	}
	return f.done()
}

func (c columns) question(row []string) (quiz.Question, error) {
	cell := func(i int) string {
		if i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	get := func(name string) string {
		i, ok := c.named[name]
		if !ok {
			return ""
		}
		return cell(i)
	}
	q := quiz.Question{Prompt: get("prompt")}
	var labels, texts []string
	for _, o := range c.options {
		if text := cell(o.column); text != "" {
			labels, texts = append(labels, o.label), append(texts, text)
		}
	}
	correct := get("correct")
	kind, ok := typeNames[normal(get("type"))]
	if !ok {
		return q, fault{quiz.BadType, get("type")}
	}
	if kind == "" && len(texts) == 0 {
		if _, ok := truthNames[normal(correct)]; ok {
			kind = quiz.TrueFalse
		} else if strings.Contains(q.Prompt, quiz.Blank) {
			kind = quiz.Gap
		}
	}
	q.Type = kind
	var err error
	switch kind {
	case quiz.TrueFalse:
		// The words may also be in the columns of the answers.
		if len(texts) > 0 {
			chosen, err := references(correct, labels, texts)
			if err != nil {
				return q, err
			}
			correct = texts[chosen[0]]
		}
		answer, ok := truthNames[normal(correct)]
		if correct == "" {
			return q, quiz.NoCorrect
		} else if !ok {
			return q, fault{unknownCorrect, correct}
		}
		q.Correct = []int{answer}
	case quiz.Gap:
		if len(texts) == 0 && correct != "" {
			texts = []string{correct}
		}
		for _, text := range texts {
			accepted := strings.FieldsFunc(text, func(r rune) bool { return r == ';' || r == '\n' })
			q.Accepted = append(q.Accepted, slices.DeleteFunc(accepted, func(s string) bool { return strings.TrimSpace(s) == "" }))
		}
	case quiz.Match:
		for _, text := range texts {
			left, right, ok := strings.Cut(text, "->")
			if !ok {
				left, right, _ = strings.Cut(text, "=")
			}
			if left, right = strings.TrimSpace(left), strings.TrimSpace(right); left == "" || right == "" {
				return q, fault{onePart, text}
			}
			q.Options, q.Matches = append(q.Options, left), append(q.Matches, right)
		}
	case quiz.Order:
		q.Options = texts
		if correct == "" {
			break
		}
		// The answers are mixed, and the correct order is given as letters.
		order, err := references(correct, labels, texts)
		if err != nil {
			return q, err
		}
		if sorted := slices.Compact(slices.Sorted(slices.Values(order))); len(sorted) != len(texts) || len(order) != len(texts) {
			return q, fault{unknownCorrect, correct}
		}
		q.Options = nil
		for _, i := range order {
			q.Options = append(q.Options, texts[i])
		}
	default:
		q.Options = texts
		if len(texts) == 0 {
			return q, quiz.BadCount
		}
		if q.Correct, err = references(correct, labels, texts); err != nil {
			return q, err
		}
		if kind == "" {
			q.Type = quiz.Single
			if len(slices.Compact(slices.Sorted(slices.Values(q.Correct)))) > 1 {
				q.Type = quiz.Multiple
			}
		}
	}
	return q, nil
}

// Sample writes an Excel file with one question of each type. Read understands all of it.
func Sample(w io.Writer, vietnamese bool) error {
	rows := [][]string{
		{"Question", "Type", "Answer A", "Answer B", "Answer C", "Answer D", "Correct"},
		{"What should you do first when you discover a fire?", "One correct answer", "Raise the alarm", "Take a photo", "Collect your things", "", "A"},
		{"What must you wear in the warehouse?", "Several correct answers", "A helmet", "Safety shoes", "Headphones", "", "A, B"},
		{"Emergency exits must always be kept clear.", "True or false", "", "", "", "", "True"},
		{"Water freezes at ___ °C and boils at ___ °C.", "Fill in the gaps", "0; zero", "100; one hundred", "", "", ""},
		{"Match each country with its capital.", "Match pairs", "Vietnam = Hanoi", "Japan = Tokyo", "France = Paris", "", ""},
		{"Put the steps for using a fire extinguisher in order.", "Put in order", "Pull the pin", "Aim at the base of the fire", "Squeeze the handle", "Sweep from side to side", ""},
	}
	if vietnamese {
		rows = [][]string{
			{"Câu hỏi", "Loại câu hỏi", "Đáp án A", "Đáp án B", "Đáp án C", "Đáp án D", "Đáp án đúng"},
			{"Khi phát hiện cháy, việc đầu tiên cần làm là gì?", "Một đáp án đúng", "Báo động cho mọi người", "Chụp ảnh", "Thu dọn đồ cá nhân", "", "A"},
			{"Phải mang những gì khi vào kho?", "Nhiều đáp án đúng", "Mũ bảo hộ", "Giày bảo hộ", "Tai nghe", "", "A, B"},
			{"Lối thoát hiểm phải luôn thông thoáng.", "Đúng hoặc sai", "", "", "", "", "Đúng"},
			{"Nước đóng băng ở ___ °C và sôi ở ___ °C.", "Điền vào chỗ trống", "0; không", "100; một trăm", "", "", ""},
			{"Ghép số điện thoại khẩn cấp với nơi cần gọi.", "Ghép cặp", "113 = Công an", "114 = Cứu hỏa", "115 = Cấp cứu", "", ""},
			{"Sắp xếp các bước dùng bình chữa cháy.", "Sắp xếp thứ tự", "Rút chốt an toàn", "Hướng vòi vào gốc lửa", "Bóp cò", "Quét vòi qua lại", ""},
		}
	}
	out, err := sheet.NewWriter(w, "xlsx")
	if err != nil {
		return err
	}
	if err := out.Widths(50, 24, 26, 26, 26, 26, 16); err != nil {
		return err
	}
	for _, row := range rows {
		if err := out.Row(row); err != nil {
			return err
		}
	}
	return out.Close()
}
