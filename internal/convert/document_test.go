package convert

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/iotest"
)

func TestDocument(t *testing.T) {
	var got string
	answer := func(w http.ResponseWriter) {}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, header, err := r.FormFile("files")
		if err != nil {
			got = err.Error()
			return
		}
		content, _ := io.ReadAll(file)
		got = r.Method + " " + r.URL.Path + " " + header.Filename + " " + string(content)
		answer(w)
	}))
	defer srv.Close()
	status := func(code int) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) { http.Error(w, "a reason", code) }
	}

	answer = func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = io.WriteString(w, "%PDF")
	}
	pdf, err := Document(t.Context(), srv.URL, "Nội quy \"1.2\".DOCX", strings.NewReader("text"))
	if err != nil {
		t.Fatal(err)
	}
	defer pdf.Close()
	if text, err := io.ReadAll(pdf); string(text) != "%PDF" || err != nil || got != "POST /forms/libreoffice/convert document.docx text" {
		t.Errorf("sent %q and received %q, %v", got, text, err)
	}

	// Only some answers are about the file. Nobody should lose a document because the address
	// of the converter is wrong.
	for name, c := range map[string]struct {
		answer       func(http.ResponseWriter)
		about, final bool
	}{
		"damaged":       {status(400), true, true},
		"too large":     {status(413), true, true},
		"out of memory": {status(422), true, true},
		"too slow":      {status(503), true, false},
		"busy":          {status(429), false, false},
		"wrong address": {status(404), false, false},
		"proxy":         {status(502), false, false},
		"other page":    {func(w http.ResponseWriter) { _, _ = io.WriteString(w, "<html>") }, false, false},
	} {
		answer = c.answer
		_, err := Document(t.Context(), srv.URL, "a.docx", strings.NewReader("text"))
		var about *Error
		if err == nil || errors.As(err, &about) != c.about || c.about && (about.Final != c.final || !strings.Contains(about.Message, "a reason")) {
			t.Errorf("%s: %v", name, err)
		}
	}

	var about *Error
	if _, err := Document(t.Context(), srv.URL, "a.docx", iotest.ErrReader(io.ErrNoProgress)); !errors.Is(err, io.ErrNoProgress) || errors.As(err, &about) {
		t.Errorf("a file that cannot be read: %v", err)
	}
	srv.Close()
	if _, err := Document(t.Context(), srv.URL, "a.docx", strings.NewReader("text")); err == nil || errors.As(err, &about) {
		t.Errorf("no converter: %v", err)
	}
}

// Uses the real converter, whose container is too large to start for every change.
func TestRealDocument(t *testing.T) {
	url := os.Getenv("TEST_OFFICE_URL")
	if url == "" {
		t.Skip("TEST_OFFICE_URL is not set")
	}
	pdf, err := Document(t.Context(), url, "a.rtf", strings.NewReader(`{\rtf1\ansi Hello}`))
	if err != nil {
		t.Fatal(err)
	}
	defer pdf.Close()
	if text, err := io.ReadAll(pdf); err != nil || !strings.HasPrefix(string(text), "%PDF-") {
		t.Errorf("got %.20q, %v", text, err)
	}
	var bad *Error
	if _, err := Document(t.Context(), url, "a.docx", strings.NewReader("PK\x03\x04 and then nothing")); !errors.As(err, &bad) || !bad.Final {
		t.Errorf("a damaged file: %v", err)
	}
}
