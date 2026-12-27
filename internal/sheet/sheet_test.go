package sheet

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWriteAndRead(t *testing.T) {
	for _, format := range []string{"csv", "xlsx"} {
		var b bytes.Buffer
		w, err := NewWriter(&b, format)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Row([]string{"Tên", "Số", "Ngày"}); err != nil {
			t.Fatal(err)
		}
		if err := w.Row("Đỗ, Dũng", 5, time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := Read(b.Bytes(), 10)
		if want := [][]string{{"Tên", "Số", "Ngày"}, {"Đỗ, Dũng", "5", "2026-12-31"}}; err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %q, %v", format, got, err)
		}
		if _, err := Read(b.Bytes(), 1); err != ErrRows {
			t.Errorf("%s: the row limit was ignored", format)
		}
	}
}

func TestFormulasAreText(t *testing.T) {
	var b bytes.Buffer
	w, _ := NewWriter(&b, "csv")
	_ = w.Row("=1+1")
	_ = w.Close()
	if got, _ := Read(b.Bytes(), 1); got[0][0] != "'=1+1" {
		t.Errorf("got %q", got)
	}
}

func TestReadSemicolonsAndBadFiles(t *testing.T) {
	if got, err := Read([]byte("a;b,c;d\r\n1;2;3"), 5); err != nil || !reflect.DeepEqual(got, [][]string{{"a", "b,c", "d"}, {"1", "2", "3"}}) {
		t.Errorf("got %q, %v", got, err)
	}
	if got, err := Read([]byte("a,b\n\n\"c\nd\",e\r\n\r\n\nf\n"), 9); err != nil || !reflect.DeepEqual(got, [][]string{{"a", "b"}, nil, {"c\nd", "e"}, nil, nil, {"f"}}) {
		t.Errorf("empty rows: got %q, %v", got, err)
	}
	if got, err := Read([]byte("a\n"+strings.Repeat("\n,\n", 5000)+"b"), 2); err != nil || len(got) != 10002 || got[10001][0] != "b" {
		t.Errorf("many empty rows: got %d rows, %v", len(got), err)
	}
	if _, err := Read(bytes.Repeat([]byte("\n"), 200_000), 2); err != nil {
		t.Errorf("only empty rows: %v", err)
	}
	if _, err := Read(append(bytes.Repeat([]byte("\n"), 200_000), 'a'), 2); err != ErrRows {
		t.Errorf("too many empty rows: %v", err)
	}
	// Older versions of Notepad save Vietnamese texts like this.
	if got, err := Read([]byte("\xff\xfe\x10\x01;\x001\x00"), 5); err != nil || !reflect.DeepEqual(got, [][]string{{"Đ", "1"}}) {
		t.Errorf("UTF-16: got %q, %v", got, err)
	}
	for _, bad := range []string{"PK\x03\x04junk", "a\x00b", "\xd0\xcf\x11\xe0"} {
		if _, err := Read([]byte(bad), 5); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
