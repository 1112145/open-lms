package quizfile

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/1112145/open-lms/internal/quiz"
	"github.com/1112145/open-lms/internal/sheet"
)

// show writes a question on one line. Correct options have a star.
func show(q quiz.Question) string {
	parts := []string{string(q.Type), q.Prompt}
	for i, o := range q.Options {
		if slices.Contains(q.Correct, i) {
			o = "*" + o
		}
		if q.Type == quiz.Match {
			o += "=" + q.Matches[i]
		}
		parts = append(parts, o)
	}
	if q.Type == quiz.TrueFalse {
		parts = append(parts, fmt.Sprint(q.Correct[0] == 0))
	}
	for _, a := range q.Accepted {
		parts = append(parts, strings.Join(a, ";"))
	}
	return strings.ReplaceAll(strings.Join(parts, " | "), "\n", "⏎")
}

func (f File) lines() []string {
	var out []string
	for _, q := range f.Questions {
		out = append(out, fmt.Sprintf("%d: %s", q.Row, show(q.Question)))
	}
	for _, p := range f.Problems {
		line := fmt.Sprintf("%d! %s", p.Row, p.Error)
		if p.Value != "" {
			line += " (" + p.Value + ")"
		}
		out = append(out, line)
	}
	return out
}

func check(t *testing.T, name, format string, f File, err error, want ...string) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	if f.Format != format {
		t.Errorf("%s: read as %s", name, f.Format)
	}
	got := f.lines()
	for i := range max(len(got), len(want)) {
		g, w := "nothing", "nothing"
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
		}
		if g != w {
			t.Errorf("%s:\n got %s\nwant %s", name, g, w)
		}
	}
}

func TestAiken(t *testing.T) {
	for _, tt := range []struct {
		name, in string
		want     []string
	}{
		{"usual form", "What is the capital of Vietnam?\nA. Huế\nB. Hà Nội\nC) Đà Nẵng\nANSWER: B\n\nWhich one floats?\nA) Wood\nB) Iron\nANSWER: A\n", []string{
			"1: single | What is the capital of Vietnam? | Huế | *Hà Nội | Đà Nẵng",
			"7: single | Which one floats? | *Wood | Iron",
		}},
		{"empty lines and long texts", "\r\nFirst line\r\nsecond line\r\n\r\n\r\nA. one\r\nand more\r\n\r\nB. two\r\nand  more\r\nB.C. is no answer here\r\n\r\nAnswer : A\r\nNext?\r\nA.yes\r\nB.no\r\nANSWER: B", []string{
			"2: single | First line⏎second line | *one and more | two and more B.C. is no answer here",
			"14: single | Next? | yes | *no",
		}},
		{"several correct answers", "Q1\nA. a\nB. b\nC. c\nĐÁP ÁN: A, C\nQ2\nA. a\nB. b\nC. c\nĐáp án đúng: BC\nQ3\nA. a\nB. b\nANSWER: B. b", []string{
			"1: multiple | Q1 | *a | b | *c",
			"6: multiple | Q2 | a | *b | *c",
			"11: single | Q3 | a | *b",
		}},
		{"no correct answer", "Q1\nA. a\nB. b\n\nQ2\nA. a\nB. b\nANSWER:\nQ3\nA. a\nB. b\nANSWER: D\nQ4\nA. a\nB. b\nQ5\nA. a\nB. b\nANSWER: A\nQ6\nA. a\nB. b", []string{
			"16: single | Q5 | *a | b",
			"1! question_answer_line",
			"5! question_correct",
			"9! question_unknown_correct (D)",
			"13! question_answer_line",
			"20! question_answer_line",
		}},
		{"other mistakes", "CHAPTER 1\n\nQ1\nA. a\nC. c\nD. d\nANSWER: A\n\nQ2\nA. a\nANSWER: A\nANSWER: B\nQ3\nA. a\nB. b\nANSWER: A\nQ3\nA. a\nB. b\nANSWER: A", []string{
			"13: single | Q3 | *a | b",
			"1! question_no_answers",
			"3! question_letters (C. c)",
			"9! question_count",
			"12! question_prompt",
			"17! question_twice",
		}},
	} {
		f, err := Read([]byte(tt.in), 1000)
		check(t, tt.name, "aiken", f, err, tt.want...)
	}
}

func TestGIFT(t *testing.T) {
	for _, tt := range []struct {
		name, in string
		want     []string
	}{
		{"all types", `// a comment
$CATEGORY: tom/dick/harry

::Tomb::Who's buried in Grant's tomb?{~no one #wrong, but close
=Grant #right ~Napoleon}

::True::The sun rises in the east.{T}

The sun rises in the west.{FALSE#No, that is where it sets.#Right!}

Moodle costs {~lots of money =nothing ~a small amount} to download.

Two plus {=two =2 =%50%twoo} equals four.

Who wrote it? {=Nguyễn Du}

Match them. {
=cat -> cat food
=dog -> dog food
=bird -> seeds
}

Which two are fruits?{~%50%apple ~%-100%car ~%50%pear}

When was it?{#1954}
`, []string{
			"4: single | Who's buried in Grant's tomb? | no one | *Grant | Napoleon",
			"7: true_false | The sun rises in the east. | true",
			"9: true_false | The sun rises in the west. | false",
			"11: single | Moodle costs ___ to download. | lots of money | *nothing | a small amount",
			"13: gap | Two plus ___ equals four. | two;2",
			"15: gap | Who wrote it? ___ | Nguyễn Du",
			"17: match | Match them. | cat=cat food | dog=dog food | bird=seeds",
			"23: multiple | Which two are fruits? | *apple | car | *pear",
			"25: gap | When was it? ___ | 1954",
		}},
		{"escaped characters", `Which is right\: \{a \= b\} or c:\\new?{=a \~\= b ~a \# b ~5 \-> 3 ~first\nsecond}` + "\n\nIf a < b\\nthen c > d{true}", []string{
			`1: single | Which is right: {a = b} or c:\new? | *a ~= b | a # b | 5 \-> 3 | first second`,
			"3: true_false | If a < b⏎then c > d | true",
		}},
		{"an export with HTML", `// question: 12  name: Q
::Q::[html]<p dir\="ltr">What is 10<sup>2</sup> in H<sub>2</sub>O&nbsp;?<br></p><p>Choose&#58; <b>one</b></p><ul><li>x</li></ul>{
	=<p>1 &lt; 2</p>#<p>yes</p>
	~%0%[plain]<b>
	~<p>3</p>
	####<p>In general</p>
}

[html]<p>The capital is {=<b>Hanoi</b>}.</p>

[html]<p>The capital is {=Hanoi}</p>

[html]<p>What is this? <img src\="@@PLUGINFILE@@/a.png"></p>{=a ~b}

What is <b>this</b>?{=A &amp; B ~C}

[markdown]*What* is <b>this</b>?{=A ~B}`, []string{
			"2: single | What is 10² in H₂O ?⏎Choose: one⏎x | *1 < 2 | <b> | 3",
			"9: gap | The capital is ___. | Hanoi",
			"11: gap | The capital is ___ | Hanoi",
			"15: single | What is this? | *A & B | C",
			"17: single | *What* is <b>this</b>? | *A | B",
			"13! question_picture",
		}},
		{"numbers", "a{#3.14}\n\nb{#=5:0 =%50%6}\n\nc{#3..3}\n\nd{#3.14:0.01}\n\ne{#1..5}\n\nf{#many}", []string{
			"1: gap | a ___ | 3.14;3,14",
			"3: gap | b ___ | 5",
			"5: gap | c ___ | 3",
			"7! question_number (3.14:0.01)",
			"9! question_number (1..5)",
			"11! question_number (many)",
		}},
		{"other ways to write it", "The capital is _____.{=Hanoi}\n\nTwo right{=a =b ~c}\n\nTwo plus two is {4}\n\nPart of the points{=a ~%50%b}\n\nStrange{~=a ~b}", []string{
			"1: gap | The capital is ___. | Hanoi",
			"3: multiple | Two right | *a | *b | c",
			"5: gap | Two plus two is ___ | 4",
			"7: single | Part of the points | *a | b",
			"9: single | Strange | *a | b",
		}},
		{"mistakes", "Describe it.{}\n\nJust a text\n\na{=b\n\nc}\n\nd{T}\ne{F}\n\nf{=a -> b =c}\n\ng{=a* =b}\n\nh{~a ~b}\n\n::i::{T}\n\nj{=%50%a}\n\nk{=a}\n\nl{=a -> b =a -> c}\n\nk {=a}", []string{
			"22: gap | k ___ | a",
			"1! question_open",
			"3! question_no_answers",
			"5! question_braces",
			"7! question_braces",
			"9! question_braces",
			"12! question_pair (c)",
			"14! question_wildcard (a*)",
			"16! question_correct",
			"18! question_prompt",
			"20! question_correct",
			"24! question_same",
			"26! question_twice",
		}},
	} {
		f, err := Read([]byte(tt.in), 1000)
		check(t, tt.name, "gift", f, err, tt.want...)
	}
}

func TestTable(t *testing.T) {
	for _, tt := range []struct {
		name, in string
		want     []string
	}{
		{"a usual Vietnamese table", "ĐỀ THI AN TOÀN;;;;;;\nSTT;Câu hỏi;Đáp án A;Đáp án B;Đáp án C;Đáp án D;Đáp án đúng\n1;Một?;a;b;c;;B\n\n2;Hai?;a;b;c;d;A, D\n3;Ba?;Đúng;Sai;;;A\n;;;;;;\n4;Bốn?;x;y;;;y\n5;Năm là đúng;;;;;Sai", []string{
			"3: single | Một? | a | *b | c",
			"5: multiple | Hai? | *a | b | c | *d",
			"6: single | Ba? | *Đúng | Sai",
			"8: single | Bốn? | x | *y",
			"9: true_false | Năm là đúng | false",
		}},
		{"numbered answers and types", "Type,Question:*,Answer 2,Answer 1,Answer 3,Correct answer\n" +
			"Multiple choice,Which number?,4,3,5,1\n" +
			"Several correct answers,Which?,b,a,c,a; c\n" +
			"True or false,Is it?,no,true,,1\n" +
			"Fill in the gaps,A ____ and ___,two;2,one;1,,\n" +
			"Fill in the gaps,Only ___,,,,one; 1\n" +
			"Match pairs,Match,b = y,a -> x = 1,,\n" +
			"Put in order,Order,b,a,c,\n" +
			"Put in order,Order it,b,a,c,3 - 1 - 2\n" +
			",Gap ___,,,,word\n", []string{
			"2: single | Which number? | *3 | 4 | 5",
			"3: multiple | Which? | *a | b | *c",
			"4: true_false | Is it? | true",
			"5: gap | A ___ and ___ | one;1 | two;2",
			"6: gap | Only ___ | one;1",
			"7: match | Match | a=x = 1 | b=y",
			"8: order | Order | a | b | c",
			"9: order | Order it | c | a | b",
			"10: gap | Gap ___ | word",
		}},
		{"mistakes", "question,a,b,c,correct,type\n,x,y,,A,\nQ1,x,y,,,\nQ2,x,y,,C,\nQ3,x,,,A,\nQ4,x,y,,A,essay\nQ5,x,y,,\"A, B\",single\nQ6,,,,maybe,true/false\nQ7,x,y,,,match\nQ8,x,y,,\"A, A\",order\nQ9 ___,x,y,,,gap\nQ10,x,X,,,order\nQ11,,,,,\nQ12,x,y,,,true/false", []string{
			"2! question_prompt",
			"3! question_correct",
			"4! question_unknown_correct (C)",
			"5! question_count",
			"6! question_type (essay)",
			"7! question_one_correct",
			"8! question_unknown_correct (maybe)",
			"9! question_pair (x)",
			"10! question_unknown_correct (A, A)",
			"11! question_gaps",
			"12! question_same",
			"13! question_count",
			"14! question_correct",
		}},
	} {
		f, err := Read([]byte(tt.in), 1000)
		check(t, tt.name, "sheet", f, err, tt.want...)
	}
}

func TestSample(t *testing.T) {
	for _, vietnamese := range []bool{false, true} {
		var b bytes.Buffer
		if err := Sample(&b, vietnamese); err != nil {
			t.Fatal(err)
		}
		f, err := Read(b.Bytes(), 100)
		if err != nil || len(f.Questions) != 6 || len(f.Problems) != 0 {
			t.Fatalf("got %q, %v", f.lines(), err)
		}
		types := map[quiz.Type]bool{}
		for _, q := range f.Questions {
			types[q.Type] = true
		}
		if len(types) != 6 {
			t.Errorf("the sample shows %d of 6 types", len(types))
		}
	}
}

func TestExcelRows(t *testing.T) {
	var b bytes.Buffer
	w, _ := sheet.NewWriter(&b, "xlsx")
	for _, row := range [][]any{{"Question", "A", "B", "Correct"}, {}, {"How many?", 1, 2, 2}, {"No answer", "x", "y"}} {
		if err := w.Row(row...); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f, err := Read(b.Bytes(), 100)
	check(t, "Excel", "sheet", f, err, "3: single | How many? | 1 | *2", "4! question_correct")
}

func TestOtherFiles(t *testing.T) {
	for _, in := range []string{"", "Just a letter.\nWith two lines.", "name,email\nA,a@example.com", "Question\nWhat?"} {
		if _, err := Read([]byte(in), 100); err != ErrNone {
			t.Errorf("%q: %v", in, err)
		}
	}
	for _, in := range []string{"PK\x03\x04 not Excel", "\x00\x01", "%PDF-1.7\n\xe2\xe3"} {
		if _, err := Read([]byte(in), 100); err == nil || err == ErrNone {
			t.Errorf("%q: %v", in, err)
		}
	}
	long := strings.Repeat("Q", 5001)
	f, err := Read([]byte(long+"{T}"), 100)
	if err != nil || len(f.Problems) != 1 || f.Problems[0].Error != quiz.BadPrompt || len(f.Problems[0].Prompt) > 110 {
		t.Errorf("got %+v, %v", f, err)
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte("Q\nA. a\nB. b\nANSWER: B"))
	f.Add([]byte("::t::[html]<p>Q\\=</p>{=a#b ~%50%c}\n\n{#1..2}"))
	f.Add([]byte("Question,A,B,Correct\nQ,a,b,\"A, B\""))
	f.Fuzz(func(t *testing.T, b []byte) {
		got, err := Read(b, 100)
		if err != nil {
			return
		}
		for _, q := range got.Questions {
			if again, err := q.Clean(); err != nil || show(again) != show(q.Question) {
				t.Errorf("a question is not clean: %+v", q)
			}
		}
		for _, p := range got.Problems {
			if p.Error == "" || p.Row < 1 {
				t.Errorf("a problem has no reason or row: %+v", p)
			}
		}
	})
}
