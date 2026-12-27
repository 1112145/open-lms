// Package certificate draws certificates as PDF files.
package certificate

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// Design says what certificates look like. Positions and widths are in millimeters, from the
// top left corner of an A4 page.
type Design struct {
	Landscape bool `json:"landscape"`
	// Locale is the language of the dates.
	Locale string `json:"locale"`
	// Frame is the color of the lines around the page, or empty.
	Frame string `json:"frame"`
	// Background is a picture that covers the page.
	Background *uuid.UUID `json:"background"`
	Blocks     []Block    `json:"blocks"`
}

// Block is something on the page: a text, a picture, or the QR code with the address where
// anyone can check the certificate.
type Block struct {
	Kind  string  `json:"kind"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Width float64 `json:"width"`

	// Text can contain the placeholders {name}, {course}, {date}, {expires} and {code}.
	Text  string `json:"text"`
	Font  string `json:"font"`
	Bold  bool   `json:"bold"`
	Align string `json:"align"`
	Color string `json:"color"`
	// Size is in points.
	Size float64 `json:"size"`

	Picture *uuid.UUID `json:"picture"`
}

const (
	Text    = "text"
	Picture = "picture"
	QRCode  = "qr"
)

func (d Design) size() (width, height float64) {
	if d.Landscape {
		return 297, 210
	}
	return 210, 297
}

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Valid reports whether the design can be drawn. The pictures are not checked.
func (d Design) Valid() bool {
	width, height := d.size()
	return (d.Locale == "en" || d.Locale == "vi") && (d.Frame == "" || hexColor.MatchString(d.Frame)) && len(d.Blocks) <= 50 &&
		!slices.ContainsFunc(d.Blocks, func(b Block) bool {
			inside := b.X >= 0 && b.X <= width && b.Y >= 0 && b.Y <= height && b.Width >= 1 && b.Width <= width
			switch b.Kind {
			case Text:
				return !inside || utf8.RuneCountInString(b.Text) > 1000 || !hexColor.MatchString(b.Color) || b.Size < 5 || b.Size > 100 ||
					fonts[b.Font].baseline == 0 || !slices.Contains([]string{"left", "center", "right"}, b.Align)
			case Picture:
				return !inside || b.Picture == nil
			}
			return !inside || b.Kind != QRCode
		})
}

// Pictures returns the files that the design needs.
func (d Design) Pictures() []uuid.UUID {
	var ids []uuid.UUID
	if d.Background != nil {
		ids = append(ids, *d.Background)
	}
	for _, b := range d.Blocks {
		if b.Kind == Picture {
			ids = append(ids, *b.Picture)
		}
	}
	return ids
}

// Default is what a new template starts with. The logo is left out when it is nil.
func Default(locale, organization, brand string, logo *uuid.UUID, logoWidth float64) Design {
	const gray, black = "#57534e", "#1c1917"
	d := Design{Landscape: true, Locale: locale, Frame: brand}
	if logo != nil {
		d.Blocks = append(d.Blocks, Block{Kind: Picture, X: (297 - logoWidth) / 2, Y: 20, Width: logoWidth, Picture: logo})
	}
	line := func(y, size float64, font string, bold bool, color, text string) {
		d.Blocks = append(d.Blocks, Block{Kind: Text, X: 30, Y: y, Width: 237, Text: text, Font: font, Bold: bold, Align: "center", Color: color, Size: size})
	}
	texts := []string{"CERTIFICATE OF COMPLETION", "This is to certify that", "has successfully completed the course", "Issued on {date}\nValid until {expires}"}
	if locale == "vi" {
		texts = []string{"CHỨNG NHẬN HOÀN THÀNH", "Chứng nhận", "đã hoàn thành khóa học", "Ngày cấp: {date}\nCó giá trị đến: {expires}"}
	}
	line(41, 13, "sans", true, gray, organization)
	line(54, 32, "serif", true, brand, texts[0])
	line(80, 13, "sans", false, gray, texts[1])
	line(89, 30, "serif", true, black, "{name}")
	line(109, 13, "sans", false, gray, texts[2])
	line(118, 20, "sans", true, black, "{course}")
	d.Blocks = append(d.Blocks,
		Block{Kind: Text, X: 30, Y: 170, Width: 120, Text: texts[3], Font: "sans", Align: "left", Color: gray, Size: 11},
		Block{Kind: QRCode, X: 237, Y: 150, Width: 30},
		Block{Kind: Text, X: 222, Y: 180, Width: 60, Text: "{code}", Font: "sans", Align: "center", Color: gray, Size: 9})
	return d
}

// Values are what the placeholders stand for on one certificate. Times are in the time zone
// of the site.
type Values struct {
	Name, Course, Code string
	// Link is the address where anyone can check the certificate.
	Link      string
	IssuedAt  time.Time
	ExpiresAt *time.Time
}

// Sample is somebody made up, to show what a design looks like.
func Sample(locale string, now time.Time) Values {
	expires := now.AddDate(1, 0, 0)
	v := Values{Name: "Alex Morgan", Course: "Workplace safety", Code: "0000-0000-0000", IssuedAt: now, ExpiresAt: &expires}
	if locale == "vi" {
		v.Name, v.Course = "Nguyễn Văn An", "An toàn lao động"
	}
	return v
}

func date(t time.Time, locale string) string {
	if locale == "vi" {
		return t.Format("02/01/2006")
	}
	return t.Format("2 January 2006")
}

// Placeholders returns the text for each placeholder.
func (v Values) Placeholders(locale string) map[string]string {
	p := map[string]string{"name": v.Name, "course": v.Course, "date": date(v.IssuedAt, locale), "expires": "", "code": v.Code}
	if v.ExpiresAt != nil {
		p["expires"] = date(*v.ExpiresAt, locale)
	}
	return p
}

// fill puts the values into a text. Lines about the expiry disappear when there is none.
func (v Values) fill(text, locale string) string {
	if v.ExpiresAt == nil {
		text = strings.Join(slices.DeleteFunc(strings.Split(text, "\n"), func(line string) bool { return strings.Contains(line, "{expires}") }), "\n")
	}
	var pairs []string
	for name, value := range v.Placeholders(locale) {
		pairs = append(pairs, "{"+name+"}", value)
	}
	// The fonts have a character for each letter with its accents, but not for loose accents.
	return norm.NFC.String(strings.NewReplacer(pairs...).Replace(text))
}
