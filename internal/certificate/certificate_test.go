package certificate

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func opener(files map[uuid.UUID][]byte) func(uuid.UUID) (io.ReadCloser, error) {
	return func(id uuid.UUID) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(files[id])), nil }
}

func encoded(t *testing.T, encode func(io.Writer) error) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := encode(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPictures(t *testing.T) {
	size := image.Rect(0, 0, 30, 10)
	photo, clear, deep := image.NewYCbCr(size, image.YCbCrSubsampleRatio420), image.NewNRGBA(size), image.NewRGBA64(size)
	clear.Set(3, 3, color.NRGBA{200, 0, 0, 100})
	deep.Set(3, 3, color.RGBA64{60000, 0, 0, 65535})
	pictures := map[string][]byte{
		"jpeg":        encoded(t, func(w io.Writer) error { return jpeg.Encode(w, photo, nil) }),
		"transparent": encoded(t, func(w io.Writer) error { return png.Encode(w, clear) }),
		"16 bits":     encoded(t, func(w io.Writer) error { return png.Encode(w, deep) }),
	}
	id := uuid.New()
	for name, data := range pictures {
		if r, err := Ratio(data); err != nil || r != 3 {
			t.Errorf("%s: ratio %v, %v", name, r, err)
		}
		for _, locale := range []string{"en", "vi"} {
			d := Default(locale, "Công ty Bình Minh", "#0f766e", &id, 40)
			d.Background = &id
			if !d.Valid() || !slices.Equal(d.Pictures(), []uuid.UUID{id, id}) {
				t.Errorf("the default design is not valid: %+v", d)
			}
			var pdf bytes.Buffer
			if err := Write(&pdf, d, Sample(locale, time.Now()), opener(map[uuid.UUID][]byte{id: data})); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			if !bytes.HasPrefix(pdf.Bytes(), []byte("%PDF-")) {
				t.Errorf("%s: not a PDF file", name)
			}
		}
	}
	for name, data := range map[string][]byte{"text": []byte("hello"), "cut off": pictures["transparent"][:40], "no data": pictures["jpeg"][:200]} {
		if err := Write(io.Discard, Default("en", "Acme", "#0f766e", &id, 40), Sample("en", time.Now()), opener(map[uuid.UUID][]byte{id: data})); !errors.Is(err, ErrBadPicture) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestValid(t *testing.T) {
	ok := Block{Kind: Text, X: 10, Y: 10, Width: 50, Font: "sans", Align: "left", Color: "#000000", Size: 12}
	for name, change := range map[string]func(*Design, *Block){
		"language":    func(d *Design, _ *Block) { d.Locale = "fr" },
		"frame":       func(d *Design, _ *Block) { d.Frame = "red" },
		"outside":     func(_ *Design, b *Block) { b.X = 211 },
		"too wide":    func(_ *Design, b *Block) { b.Width = 297 },
		"font":        func(_ *Design, b *Block) { b.Font = "../sans" },
		"color":       func(_ *Design, b *Block) { b.Color = "" },
		"size":        func(_ *Design, b *Block) { b.Size = 0 },
		"align":       func(_ *Design, b *Block) { b.Align = "" },
		"long text":   func(_ *Design, b *Block) { b.Text = strings.Repeat("a", 1001) },
		"no picture":  func(_ *Design, b *Block) { b.Kind = Picture },
		"kind":        func(_ *Design, b *Block) { b.Kind = "video" },
		"many blocks": func(d *Design, b *Block) { d.Blocks = make([]Block, 50) },
	} {
		d, b := Design{Locale: "en"}, ok
		change(&d, &b)
		if d.Blocks = append(d.Blocks, b); d.Valid() {
			t.Errorf("%s: accepted", name)
		}
	}
	if d := (Design{Locale: "en", Blocks: []Block{ok}}); !d.Valid() {
		t.Error("a good design was refused")
	}
}

func TestFill(t *testing.T) {
	at := time.Date(2030, 3, 5, 0, 0, 0, 0, time.UTC)
	// The name uses loose accents, as some computers write them.
	v := Values{Name: "Nguye\u0302\u0303n {course}", Course: "Fire", Code: "12AB", IssuedAt: at}
	const text = "{name}: {course} {code}\nIssued {date}\nValid until {expires}"
	if got := v.fill(text, "vi"); got != "Nguy\u1ec5n {course}: Fire 12AB\nIssued 05/03/2030" {
		t.Errorf("got %q", got)
	}
	v.ExpiresAt = &at
	if got := v.fill(text, "en"); !strings.HasSuffix(got, "Issued 5 March 2030\nValid until 5 March 2030") {
		t.Errorf("got %q", got)
	}
}

func TestLongTextsGetSmaller(t *testing.T) {
	p := &page{loaded: map[string]bool{}}
	p.start(Design{})
	b := Block{Width: 150, Size: 30, Font: "serif", Color: "#000000"}
	if err := p.text(b, "", ""); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]int{
		"An": 1, strings.Repeat("Nguyễn ", 5): 1, strings.Repeat("Nguyễn ", 8): 2, strings.Repeat("an toàn lao động ", 12): 3, strings.Repeat("a", 200): 1,
	} {
		if err := p.pdf.SetFontSize(b.Size); err != nil {
			t.Fatal(err)
		}
		lines, size, err := p.fit(b, text, "Nguyễn Văn An")
		if err != nil || len(lines) != want || float64(len(lines))*size > 1.2*b.Size {
			t.Errorf("%.20s: %d lines of size %.1f, want %d lines, %v", text, len(lines), size, want, err)
		}
		for _, line := range lines {
			if w, _ := p.pdf.MeasureTextWidth(line); w > b.Width && size > 4 {
				t.Errorf("%.20s: %.0f mm wide", text, w)
			}
		}
	}
}

// Every letter of Vietnamese, with and without each tone.
func TestFontsKnowVietnamese(t *testing.T) {
	const letters = "aàảãáạăằẳẵắặâầẩẫấậbcdđeèẻẽéẹêềểễếệghiìỉĩíịklmnoòỏõóọôồổỗốộơờởỡớợpqrstuùủũúụưừửữứựvxyỳỷỹýỵ"
	for font := range fonts {
		for _, bold := range []bool{false, true} {
			p := &page{loaded: map[string]bool{}}
			p.start(Design{})
			if err := p.text(Block{Width: 100, Size: 10, Font: font, Bold: bold, Color: "#000000"}, "a", "a"); err != nil {
				t.Fatal(err)
			}
			for _, r := range letters + strings.ToUpper(letters) + "0123456789-–—“”‘’…().,:;/&" {
				if ok, err := p.pdf.IsCurrFontContainGlyph(r); err != nil || !ok {
					t.Errorf("%s has no %c, %v", font, r, err)
				}
			}
		}
	}
	for name, want := range map[string]bool{"sans": true, "serif-bold": true, "": false, "../design.go": false, "mono": false} {
		if _, err := Font(name); (err == nil) != want {
			t.Errorf("font %q: %v", name, err)
		}
	}
}
