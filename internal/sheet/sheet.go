// Package sheet reads and writes tables as CSV and Excel files.
package sheet

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/unicode"
)

func ContentType(format string) string {
	if format == "csv" {
		return "text/csv; charset=utf-8"
	}
	return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
}

type Writer struct {
	w      io.Writer
	csv    *csv.Writer
	excel  *excelize.File
	stream *excelize.StreamWriter
	date   int
	row    int
}

func NewWriter(w io.Writer, format string) (*Writer, error) {
	if format == "csv" {
		// The mark tells Excel that the file is UTF-8, which it needs for Vietnamese.
		if _, err := io.WriteString(w, "\ufeff"); err != nil {
			return nil, err
		}
		return &Writer{w: w, csv: csv.NewWriter(w)}, nil
	}
	f := excelize.NewFile()
	stream, err := f.NewStreamWriter("Sheet1")
	if err != nil {
		return nil, err
	}
	layout := "yyyy-mm-dd"
	date, err := f.NewStyle(&excelize.Style{CustomNumFmt: &layout})
	if err != nil {
		return nil, err
	}
	return &Writer{w: w, excel: f, stream: stream, date: date}, nil
}

// Widths sets the widths of the first columns, in characters. It must come before the rows and
// does nothing for a CSV file.
func (s *Writer) Widths(widths ...float64) error {
	if s.stream == nil {
		return nil
	}
	for i, w := range widths {
		if err := s.stream.SetColWidth(i+1, i+1, w); err != nil {
			return err
		}
	}
	return nil
}

// Row accepts texts, whole numbers and times. A single []string is spread over the columns.
func (s *Writer) Row(values ...any) error {
	if len(values) == 1 {
		if list, ok := values[0].([]string); ok {
			values = nil
			for _, v := range list {
				values = append(values, v)
			}
		}
	}
	s.row++
	if s.csv != nil {
		record := make([]string, len(values))
		for i, v := range values {
			switch v := v.(type) {
			case time.Time:
				record[i] = v.Format(time.DateOnly)
			case string:
				record[i] = safe(v)
			default:
				record[i] = fmt.Sprint(v)
			}
		}
		return s.csv.Write(record)
	}
	cells := make([]any, len(values))
	for i, v := range values {
		if t, ok := v.(time.Time); ok {
			// Excel has no time zones, so it gets the local day as it is.
			v = excelize.Cell{StyleID: s.date, Value: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
		}
		cells[i] = v
	}
	cell, err := excelize.CoordinatesToCellName(1, s.row)
	if err != nil {
		return err
	}
	return s.stream.SetRow(cell, cells)
}

// safe stops spreadsheet programs from running a text in a CSV file as a formula.
func safe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func (s *Writer) Close() error {
	if s.csv != nil {
		s.csv.Flush()
		return s.csv.Error()
	}
	defer s.excel.Close()
	if err := s.stream.Flush(); err != nil {
		return err
	}
	return s.excel.Write(s.w)
}

var (
	ErrFormat = errors.New("not a CSV or Excel file")
	ErrRows   = errors.New("too many rows")
)

// table collects rows. Empty rows do not count towards the limit, because Excel files often have
// thousands of them that only carry a format.
type table struct {
	rows      [][]string
	used, max int
}

const maxEmpty = 100_000

func (t *table) add(row []string) error {
	empty := true
	for _, cell := range row {
		empty = empty && cell == ""
	}
	if empty {
		row = nil
	} else {
		t.used++
	}
	t.rows = append(t.rows, row)
	if t.used > t.max || len(t.rows) > t.max+maxEmpty {
		return ErrRows
	}
	return nil
}

// IsExcel tells an Excel file from a text file.
func IsExcel(b []byte) bool {
	return bytes.HasPrefix(b, []byte("PK\x03\x04"))
}

// Text returns the contents of a text file. It must be UTF-8 or marked as UTF-16, which older
// Windows programs offer for texts with Vietnamese letters.
func Text(b []byte) ([]byte, error) {
	if bytes.HasPrefix(b, []byte("\xff\xfe")) || bytes.HasPrefix(b, []byte("\xfe\xff")) {
		var err error
		if b, err = unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM).NewDecoder().Bytes(b); err != nil {
			return nil, ErrFormat
		}
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return nil, ErrFormat
	}
	return b, nil
}

// Read returns the rows of a CSV file or of the first sheet of an Excel file, including empty
// rows, so that the positions are those that people see. maxRows limits the other rows.
func Read(b []byte, maxRows int) ([][]string, error) {
	if IsExcel(b) {
		return readExcel(b, maxRows)
	}
	b, err := Text(b)
	if err != nil {
		return nil, err
	}
	r := csv.NewReader(bytes.NewReader(b))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	// Excel uses semicolons in countries that write decimals with a comma, such as Vietnam.
	first, _, _ := bytes.Cut(b, []byte("\n"))
	r.Comma = ','
	for _, c := range ";\t" {
		if bytes.Count(first, []byte(string(c))) > bytes.Count(first, []byte(string(r.Comma))) {
			r.Comma = c
		}
	}
	t := table{max: maxRows}
	line, end := 1, int64(0)
	for {
		row, err := r.Read()
		if err == io.EOF {
			return t.rows, nil
		}
		if err != nil {
			return nil, ErrFormat
		}
		// The reader leaves out empty lines.
		start, _ := r.FieldPos(0)
		for range start - line {
			if err := t.add(nil); err != nil {
				return nil, err
			}
		}
		if err := t.add(row); err != nil {
			return nil, err
		}
		line += bytes.Count(b[end:r.InputOffset()], []byte("\n"))
		end = r.InputOffset()
	}
}

func readExcel(b []byte, maxRows int) ([][]string, error) {
	// The limits stop a small file from unpacking into a huge one.
	f, err := excelize.OpenReader(bytes.NewReader(b), excelize.Options{UnzipSizeLimit: 100 << 20, UnzipXMLSizeLimit: 100 << 20})
	if err != nil {
		return nil, ErrFormat
	}
	defer f.Close()
	r, err := f.Rows(f.GetSheetName(0))
	if err != nil {
		return nil, ErrFormat
	}
	defer r.Close()
	t := table{max: maxRows}
	for r.Next() {
		row, err := r.Columns()
		if err != nil {
			return nil, ErrFormat
		}
		if err := t.add(row); err != nil {
			return nil, err
		}
	}
	return t.rows, r.Error()
}
