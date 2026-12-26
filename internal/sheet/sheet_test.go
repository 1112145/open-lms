package sheet

import (
	"bytes"
	"reflect"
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
		if _, err := Read(b.Bytes(), 1); err == nil {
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
	for _, bad := range []string{"PK\x03\x04junk", "\xff\xfea\x00"} {
		if _, err := Read([]byte(bad), 5); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
