package authoring

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestOfficeText(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range []string{"word/document.xml", "ppt/slides/slide1.xml", "word/private.xml"} {
		f, _ := z.Create(name)
		f.Write([]byte(`<w:p><w:t>An toàn &amp; sức khỏe</w:t></w:p>`))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := Document(b.Bytes()); err != nil || got != "An toàn & sức khỏe\nAn toàn & sức khỏe\n" {
		t.Fatal(got, err)
	}
}
