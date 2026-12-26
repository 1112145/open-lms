package httpapi

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
)

var inlineScript = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// newSite serves the frontend. It also returns the hashes of the page's inline scripts, for
// the Content-Security-Policy header, so that no other inline script can run.
func newSite(files fs.FS) (http.Handler, string, error) {
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return nil, "", fmt.Errorf("frontend: %w", err)
	}
	var hashes strings.Builder
	for _, m := range inlineScript.FindAllSubmatch(index, -1) {
		h := sha256.Sum256(m[1])
		hashes.WriteString(" 'sha256-" + base64.StdEncoding.EncodeToString(h[:]) + "'")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(files, name); err != nil || info.IsDir() {
			if strings.HasPrefix(name, "_app/") {
				http.NotFound(w, r)
				return
			}
			// Any other address is a page of the frontend, which has its own router.
			name = "index.html"
		}
		cache := "no-cache"
		if strings.HasPrefix(name, "_app/immutable/") {
			cache = "public, max-age=31536000, immutable"
		}
		h := w.Header()
		h.Set("Cache-Control", cache)
		h.Set("Vary", "Accept-Encoding")
		if t := mime.TypeByExtension(path.Ext(name)); t != "" {
			h.Set("Content-Type", t)
		}
		for _, enc := range []struct{ name, ext string }{{"br", ".br"}, {"gzip", ".gz"}} {
			if !strings.Contains(r.Header.Get("Accept-Encoding"), enc.name) {
				continue
			}
			if b, err := fs.ReadFile(files, name+enc.ext); err == nil {
				h.Set("Content-Encoding", enc.name)
				_, _ = w.Write(b)
				return
			}
		}
		b, err := fs.ReadFile(files, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}), hashes.String(), nil
}
