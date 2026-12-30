// Package subtitle reads the texts that appear in a video while people speak.
package subtitle

import (
	"errors"
	"fmt"
	"html"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/1112145/open-lms/internal/sheet"
)

// MaxSize is enough for a whole day of speaking.
const MaxSize = 2 << 20

var ErrFormat = errors.New("not a file with subtitles")

// Is reports whether a file has subtitles, going by its name.
func Is(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".srt" || ext == ".vtt"
}

var (
	timing = regexp.MustCompile(`^\s*(\d{1,3}):(\d{1,2}):(\d{1,2})[,.](\d{1,3})\s*-->\s*(\d{1,3}):(\d{1,2}):(\d{1,2})[,.](\d{1,3})`)
	number = regexp.MustCompile(`^\s*\d+\s*$`)
	// Fonts, colors and positions, for which browsers have their own rules.
	style = regexp.MustCompile(`(?i)\{\\[^}]*\}|</?font[^>]*>`)
	// What is left of bold, italic and underlined text after escaping.
	mark   = regexp.MustCompile(`(?i)&lt;(/?[biu])&gt;`)
	escape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	tag    = regexp.MustCompile(`<[^>]*>`)
)

// WebVTT returns the contents of an SRT or WebVTT file as WebVTT, the only format that browsers
// know.
func WebVTT(b []byte) ([]byte, error) {
	b, err := sheet.Text(b)
	if err != nil {
		return nil, ErrFormat
	}
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(b))
	if strings.HasPrefix(text, "WEBVTT") {
		if !strings.Contains(text, "-->") {
			return nil, ErrFormat
		}
		return []byte(text), nil
	}
	var out strings.Builder
	out.WriteString("WEBVTT\n")
	found := false
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if t := timing.FindStringSubmatch(line); t != nil {
			found = true
			// 1,5 is one and a half seconds.
			fmt.Fprintf(&out, "\n%02s:%02s:%02s.%s --> %02s:%02s:%02s.%s\n",
				t[1], t[2], t[3], (t[4] + "00")[:3], t[5], t[6], t[7], (t[8] + "00")[:3])
			continue
		}
		// The number of the next text belongs to neither of them. An empty line would end this one.
		next := i+1 < len(lines) && timing.MatchString(lines[i+1])
		line = strings.TrimSpace(style.ReplaceAllString(line, ""))
		if !found || line == "" || next && number.MatchString(line) {
			continue
		}
		out.WriteString(mark.ReplaceAllStringFunc(escape.Replace(line), func(m string) string {
			return "<" + strings.ToLower(m[4:len(m)-4]) + ">"
		}) + "\n")
	}
	if !found {
		return nil, ErrFormat
	}
	return []byte(out.String()), nil
}

// Text returns only what people say in a WebVTT file.
func Text(vtt []byte) string {
	var out []string
	speaking := false
	for line := range strings.SplitSeq(string(vtt), "\n") {
		switch line = strings.TrimSpace(line); {
		case strings.Contains(line, "-->"):
			speaking = true
		case line == "":
			speaking = false
		case speaking:
			out = append(out, html.UnescapeString(tag.ReplaceAllString(line, "")))
		}
	}
	return strings.Join(out, "\n")
}
