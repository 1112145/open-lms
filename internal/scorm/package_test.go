package scorm

import (
	"archive/zip"
	"bytes"
	"fmt"
	"testing"
)

func TestPackagePaths(t *testing.T) {
	for _, item := range []struct {
		href, extra string
		valid       bool
	}{
		{"./start.html", "", true},
		{"start.html?scene=1#next", "", true},
		{"../start.html", "", false},
		{"%2e%2e/start.html", "", false},
		{"https://example.org/", "", false},
		{"//example.org/", "", false},
		{"start.html", "../outside", false},
		{"start.html", "start.html", false},
		{"start.html", "folder\\bad", false},
		{"missing.html", "", false},
	} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		m, err := z.Create("imsmanifest.xml")
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(m, `<manifest><metadata><schemaversion>1.2</schemaversion></metadata><organizations><organization><item identifierref="a"/></organization></organizations><resources><resource identifier="a" href="%s"/></resources></manifest>`, item.href)
		for _, name := range []string{"start.html", item.extra} {
			if name != "" {
				if _, err = z.Create(name); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err = z.Close(); err != nil {
			t.Fatal(err)
		}
		reader, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = Inspect(reader); (err == nil) != item.valid {
			t.Errorf("%+v: %v", item, err)
		}
	}
}
