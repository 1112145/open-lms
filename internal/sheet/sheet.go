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

var ErrFormat = errors.New("not a CSV or Excel file")

// Read returns the rows of a CSV file or of the first sheet of an Excel file.
func Read(b []byte, maxRows int) ([][]string, error) {
	if bytes.HasPrefix(b, []byte("PK\x03\x04")) {
		return readExcel(b, maxRows)
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return nil, ErrFormat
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
	var rows [][]string
	for {
		row, err := r.Read()
		if err == io.EOF {
			return rows, nil
		}
		if err != nil {
			return nil, ErrFormat
		}
		if rows = append(rows, row); len(rows) > maxRows {
			return nil, ErrFormat
		}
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
	var rows [][]string
	for r.Next() {
		row, err := r.Columns()
		if err != nil {
			return nil, ErrFormat
		}
		if rows = append(rows, row); len(rows) > maxRows {
			return nil, ErrFormat
		}
	}
	return rows, r.Error()
}
