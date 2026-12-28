// Package scorm reads the default organization of a SCORM package.
// All paths are relative to the root of the archive.
package scorm

import (
	"archive/zip"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"strings"
	"unicode/utf8"
)

var ErrPackage = errors.New("invalid SCORM package")

type Package struct {
	Version string `json:"version"`
	Items   []Item `json:"items"`
}
type Item struct {
	Title string `json:"title"`
	Href  string `json:"href"`
	Data  string `json:"data"`
}
type item struct {
	Ref      string `xml:"identifierref,attr"`
	Title    string `xml:"title"`
	Params   string `xml:"parameters,attr"`
	Data     string `xml:"dataFromLMS"`
	Children []item `xml:"item"`
}
type resource struct {
	ID   string `xml:"identifier,attr"`
	Base string `xml:"base,attr"`
	Href string `xml:"href,attr"`
}
type manifest struct {
	XMLName       xml.Name `xml:"manifest"`
	Version       string   `xml:"metadata>schemaversion"`
	Base          string   `xml:"base,attr"`
	Organizations struct {
		Default string `xml:"default,attr"`
		List    []struct {
			ID    string `xml:"identifier,attr"`
			Items []item `xml:"item"`
		} `xml:"organization"`
	} `xml:"organizations"`
	Resources struct {
		Base string     `xml:"base,attr"`
		List []resource `xml:"resource"`
	} `xml:"resources"`
}

func local(name string) bool {
	return name != "." && len(name) <= 1024 && fs.ValidPath(name) && !strings.ContainsAny(name, "\x00\\:") && utf8.ValidString(name)
}

// Inspect rejects unsafe paths, links, duplicate entries and oversized archives
// before writing anything to storage. Never use archive names as storage keys.
func Inspect(z *zip.Reader) (Package, error) {
	var p Package
	if len(z.File) > 10000 {
		return p, ErrPackage
	}
	files := map[string]*zip.File{}
	remaining := uint64(2 << 30)
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !local(f.Name) || !f.Mode().IsRegular() || files[f.Name] != nil || f.UncompressedSize64 > remaining {
			return p, ErrPackage
		}
		remaining -= f.UncompressedSize64
		files[f.Name] = f
	}
	m := files["imsmanifest.xml"]
	if m == nil || m.UncompressedSize64 > 2<<20 {
		return p, ErrPackage
	}
	stream, err := m.Open()
	if err != nil {
		return p, ErrPackage
	}
	defer stream.Close()
	b, err := io.ReadAll(io.LimitReader(stream, (2<<20)+1))
	var doc manifest
	if err != nil || len(b) > 2<<20 || xml.Unmarshal(b, &doc) != nil {
		return p, ErrPackage
	}
	version := strings.TrimSpace(doc.Version)
	switch {
	case version == "1.2":
		p.Version = "1.2"
	case strings.HasPrefix(version, "2004"), version == "1.3":
		p.Version = "2004"
	default:
		return p, ErrPackage
	}
	resources := map[string]resource{}
	for _, r := range doc.Resources.List {
		if r.ID == "" || resources[r.ID].ID != "" {
			return p, ErrPackage
		}
		resources[r.ID] = r
	}
	var walk func([]item, int) error
	walk = func(items []item, depth int) error {
		if depth > 64 {
			return ErrPackage
		}
		for _, i := range items {
			if i.Ref != "" {
				r, ok := resources[i.Ref]
				if !ok || r.Href == "" || len(p.Items) >= 500 {
					return ErrPackage
				}
				u, err := url.Parse(doc.Base + doc.Resources.Base + r.Base + r.Href)
				if err != nil || u.IsAbs() || u.Host != "" || u.Opaque != "" {
					return ErrPackage
				}
				u.Path = strings.TrimPrefix(u.Path, "./")
				u.RawPath = ""
				if !local(u.Path) || files[u.Path] == nil {
					return ErrPackage
				}
				if i.Params != "" {
					if u.RawQuery != "" {
						u.RawQuery += "&"
					}
					u.RawQuery += strings.TrimLeft(i.Params, "?&")
				}
				p.Items = append(p.Items, Item{strings.TrimSpace(i.Title), u.String(), i.Data})
			}
			if len(i.Children) > 0 {
				if err := walk(i.Children, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, org := range doc.Organizations.List {
		if doc.Organizations.Default == "" || org.ID == doc.Organizations.Default {
			if err := walk(org.Items, 0); err != nil {
				return p, err
			}
			break
		}
	}
	if len(p.Items) == 0 {
		return p, ErrPackage
	}
	return p, nil
}

// Completed interprets only the status fields for the published edition.
// Other fields, including location, score and suspend_data, round-trip unchanged.
func Completed(version string, raw json.RawMessage) (bool, error) {
	var c struct {
		Core struct {
			Status string `json:"lesson_status"`
		} `json:"core"`
		Completion string `json:"completion_status"`
		Success    string `json:"success_status"`
	}
	if len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &c) != nil {
		return false, ErrPackage
	}
	if version == "1.2" {
		return c.Core.Status == "passed" || c.Core.Status == "completed", nil
	}
	return c.Success == "passed" || c.Completion == "completed" && c.Success != "failed", nil
}
