package authoring

import (
	"context"
	"html"
	"io"
	"strings"

	htmlparser "golang.org/x/net/html"
)

// Texts identifies the values a model may change. IDs, URLs, HTML structure
// and scoring rules stay on the server.
type Texts struct {
	fields []*string
	markup []func()
}

func (t *Texts) Add(fields ...*string) {
	for _, p := range fields {
		if strings.TrimSpace(*p) != "" {
			t.fields = append(t.fields, p)
		}
	}
}
func (t *Texts) List(values []string) {
	for i := range values {
		t.Add(&values[i])
	}
}

func (t *Texts) HTML(field *string) error {
	z := htmlparser.NewTokenizer(strings.NewReader(*field))
	var parts []func() string
	for {
		typ := z.Next()
		if typ == htmlparser.ErrorToken {
			if z.Err() != io.EOF {
				return z.Err()
			}
			break
		}
		if typ == htmlparser.TextToken {
			text := string(z.Text())
			t.Add(&text)
			parts = append(parts, func() string { return html.EscapeString(text) })
		} else {
			raw := string(z.Raw())
			parts = append(parts, func() string { return raw })
		}
	}
	t.markup = append(t.markup, func() {
		var b strings.Builder
		for _, part := range parts {
			b.WriteString(part())
		}
		*field = b.String()
	})
	return nil
}

func (t *Texts) Translate(ctx context.Context, m Model, lang string) error {
	// Split at field boundaries so no text is silently dropped.
	left := t.fields
	total := 0
	for len(left) > 0 {
		n, size := 0, 0
		for n < len(left) && n < 150 && size < 10000 {
			size += len(*left[n])
			n++
		}
		total += size
		if total > 100000 {
			return ErrSize
		}
		var result struct{ Texts []string }
		in := map[string]any{"language": lang, "texts": left[:n]}
		if err := m.Generate(ctx, `Translate texts into the specified language. Preserve order, spaces, line breaks and ___ blanks. Return {"texts":["..."]} with exactly one string per input string.`, in, &result); err != nil {
			return err
		}
		if len(result.Texts) != n {
			return ErrModel
		}
		for i, text := range result.Texts {
			if strings.TrimSpace(text) == "" || len(text) > 100000 {
				return ErrModel
			}
			*left[i] = text
		}
		left = left[n:]
	}
	for _, render := range t.markup {
		render()
	}
	return nil
}
