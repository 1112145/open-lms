package certificate

import (
	"bytes"
	"embed"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg" // for image.Decode
	"image/png"
	"io"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/signintech/gopdf"
	"rsc.io/qr"
)

//go:embed fonts/*.ttf
var fontFiles embed.FS

// baseline is where the letters stand, counted from the top of a line as a part of the font
// size. It is the same place where browsers put them when lines are this much higher than the
// letters, so the editor shows texts where they will be printed.
const lineHeight = 1.3

var fonts = map[string]struct {
	file     string
	baseline float64
}{
	"sans":  {"BeVietnamPro", 1.0175},
	"serif": {"Trirong", 0.983},
}

// Font returns a font file. The name is, for example, "sans" or "serif-bold".
func Font(name string) ([]byte, error) {
	name, bold := strings.CutSuffix(name, "-bold")
	return fontFiles.ReadFile(fontPath(name, bold))
}

func fontPath(font string, bold bool) string {
	if bold {
		return "fonts/" + fonts[font].file + "-Bold.ttf"
	}
	return "fonts/" + fonts[font].file + "-Regular.ttf"
}

// ErrBadPicture means that a picture is not a PNG or JPEG file, or far too large.
var ErrBadPicture = errors.New("the picture cannot be used")

// Pictures larger than this need too much memory.
const maxPixels = 40_000_000

type page struct {
	pdf    gopdf.GoPdf
	loaded map[string]bool
	open   func(uuid.UUID) (io.ReadCloser, error)
}

// Write draws a certificate. It opens the pictures of the design with the given function.
func Write(w io.Writer, d Design, v Values, open func(uuid.UUID) (io.ReadCloser, error)) error {
	p := &page{loaded: map[string]bool{}, open: open}
	width, height := p.start(d)
	p.pdf.SetInfo(gopdf.PdfInfo{Title: v.Course + " - " + v.Name, CreationDate: v.IssuedAt})
	if d.Background != nil {
		if err := p.picture(*d.Background, 0, 0, width, height); err != nil {
			return err
		}
	}
	if d.Frame != "" {
		p.pdf.SetStrokeColor(rgb(d.Frame))
		for _, line := range []struct{ inset, width float64 }{{8, 1}, {10.5, 0.3}} {
			p.pdf.SetLineWidth(line.width)
			p.pdf.RectFromUpperLeft(line.inset, line.inset, width-2*line.inset, height-2*line.inset)
		}
	}
	sample := Sample(d.Locale, v.IssuedAt)
	for _, b := range d.Blocks {
		var err error
		switch b.Kind {
		case Text:
			err = p.text(b, v.fill(b.Text, d.Locale), sample.fill(b.Text, d.Locale))
		case Picture:
			err = p.picture(*b.Picture, b.X, b.Y, b.Width, 0)
		case QRCode:
			err = p.qr(v.Link, b)
		}
		if err != nil {
			return err
		}
	}
	return p.pdf.Write(w)
}

func (p *page) start(d Design) (width, height float64) {
	width, height = d.size()
	p.pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: width, H: height}, Unit: gopdf.UnitMM})
	p.pdf.AddPage()
	return width, height
}

func rgb(color string) (r, g, b uint8) {
	n, _ := strconv.ParseUint(color[1:], 16, 32)
	return uint8(n >> 16), uint8(n >> 8), uint8(n)
}

func (p *page) text(b Block, text, sample string) error {
	font := fontPath(b.Font, b.Bold)
	if !p.loaded[font] {
		data, err := fontFiles.ReadFile(font)
		if err != nil {
			return err
		}
		if err := p.pdf.AddTTFFontData(font, data); err != nil {
			return err
		}
		p.loaded[font] = true
	}
	if err := p.pdf.SetFont(font, "", b.Size); err != nil {
		return err
	}
	lines, size, err := p.fit(b, text, sample)
	if err != nil {
		return err
	}
	p.pdf.SetTextColor(rgb(b.Color))
	unit := p.pdf.PointsToUnits(size)
	for i, line := range lines {
		width, err := p.pdf.MeasureTextWidth(line)
		if err != nil {
			return err
		}
		x := b.X
		switch b.Align {
		case "center":
			x += (b.Width - width) / 2
		case "right":
			x += b.Width - width
		}
		p.pdf.SetXY(x, b.Y+unit*(float64(i)*lineHeight+fonts[b.Font].baseline))
		if err := p.pdf.Text(line); err != nil {
			return err
		}
	}
	return nil
}

// fit breaks a text into lines. When it is longer than the sample that the design was made with,
// it gets smaller until it needs hardly more room, so that it does not run into other blocks.
func (p *page) fit(b Block, text, sample string) (lines []string, size float64, err error) {
	planned, _, err := p.wrap(sample, b.Width)
	if err != nil {
		return nil, 0, err
	}
	for size = b.Size; ; size *= 0.97 {
		if err := p.pdf.SetFontSize(size); err != nil {
			return nil, 0, err
		}
		lines, fits, err := p.wrap(text, b.Width)
		if err != nil || size < 4 || (fits && float64(len(lines))*size <= 1.2*float64(len(planned))*b.Size) {
			return lines, size, err
		}
	}
}

// wrap breaks a text into lines, and reports whether every line fits into the width.
func (p *page) wrap(text string, width float64) (lines []string, fits bool, err error) {
	fits = true
	for part := range strings.SplitSeq(text, "\n") {
		line := ""
		for i, word := range strings.Fields(part) {
			longer := line + " " + word
			if i == 0 {
				longer = word
			}
			w, err := p.pdf.MeasureTextWidth(longer)
			if err != nil {
				return nil, false, err
			}
			if w <= width {
				line = longer
				continue
			}
			if i > 0 {
				lines = append(lines, line)
				if w, err = p.pdf.MeasureTextWidth(word); err != nil {
					return nil, false, err
				}
			}
			line = word
			fits = fits && w <= width
		}
		lines = append(lines, line)
	}
	return lines, fits, nil
}

// picture draws a picture. Without a height it keeps its proportions.
func (p *page) picture(id uuid.UUID, x, y, width, height float64) error {
	file, err := p.open(id)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	ratio, err := Ratio(data)
	if err != nil {
		return err
	}
	if height == 0 {
		height = width / ratio
	}
	size := &gopdf.Rect{W: width, H: height}
	img, err := gopdf.ImageHolderByBytes(data)
	if err != nil {
		return err
	}
	if p.pdf.ImageByHolder(img, x, y, size) == nil {
		return nil
	}
	// The library does not know every kind of PNG, so try again with a common one.
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ErrBadPicture
	}
	common := image.NewNRGBA(decoded.Bounds())
	draw.Draw(common, common.Bounds(), decoded, common.Bounds().Min, draw.Src)
	var again bytes.Buffer
	if err := png.Encode(&again, common); err != nil {
		return err
	}
	if img, err = gopdf.ImageHolderByBytes(again.Bytes()); err != nil {
		return err
	}
	if p.pdf.ImageByHolder(img, x, y, size) != nil {
		return ErrBadPicture
	}
	return nil
}

// Ratio returns the width of a picture divided by its height.
func Ratio(data []byte) (float64, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width == 0 || c.Height == 0 || c.Width > maxPixels/c.Height {
		return 0, ErrBadPicture
	}
	return float64(c.Width) / float64(c.Height), nil
}

func (p *page) qr(link string, b Block) error {
	code, err := qr.Encode(link, qr.M)
	if err != nil {
		return err
	}
	img, err := gopdf.ImageHolderByBytes(code.PNG())
	if err != nil {
		return err
	}
	return p.pdf.ImageByHolder(img, b.X, b.Y, &gopdf.Rect{W: b.Width, H: b.Width})
}
