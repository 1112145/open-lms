package authoring

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

var ErrFile = errors.New("unsupported document")

// Document reads plain text, Word and PowerPoint without executing macros,
// rendering media or following links. Bound both the XML and the resulting text.
func Document(b []byte) (string, error) {
	if !bytes.HasPrefix(b, []byte("PK\x03\x04")) {
		if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 || len(bytes.TrimSpace(b)) == 0 {
			return "", ErrFile
		}
		if len(b) > 80000 {
			return "", ErrSize
		}
		return string(b), nil
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) > 5000 {
		return "", ErrFile
	}
	var text strings.Builder
	left := uint64(16 << 20)
	for _, f := range z.File {
		if f.Name != "word/document.xml" && !(strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml")) {
			continue
		}
		if f.UncompressedSize64 > left {
			return "", ErrSize
		}
		left -= f.UncompressedSize64
		in, err := f.Open()
		if err != nil {
			return "", ErrFile
		}
		err = readXML(in, &text)
		in.Close()
		if err != nil {
			return "", err
		}
	}
	if strings.TrimSpace(text.String()) == "" {
		return "", ErrFile
	}
	return text.String(), nil
}

func readXML(r io.Reader, out *strings.Builder) error {
	d := xml.NewDecoder(r)
	var inText bool
	for {
		token, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return ErrFile
		}
		switch t := token.(type) {
		case xml.StartElement:
			inText = t.Name.Local == "t"
		case xml.CharData:
			if inText {
				out.Write(t)
			}
		case xml.EndElement:
			inText = false
			if t.Name.Local == "p" {
				out.WriteByte('\n')
			}
		}
		if out.Len() > 80000 {
			return ErrSize
		}
	}
}
