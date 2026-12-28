package files

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
)

// What pages show instead of a file, in the column "view".
const (
	// Waiting means that the worker still has to make it. Until then people get the file itself.
	Waiting = "waiting"
	// Failed means that it cannot be made, for example because the file is damaged.
	Failed = "failed"
	// PDF is for documents, see AsPDF.
	PDF = "pdf"
	// HLS is for videos, see Part.
	HLS = "hls"
)

var (
	documents = []string{".doc", ".docx", ".docm", ".odt", ".rtf", ".ppt", ".pptx", ".pptm", ".pps", ".ppsx", ".odp"}
	videos    = []string{".mp4", ".m4v", ".mov", ".webm", ".mkv", ".avi", ".wmv", ".asf", ".flv", ".mpg", ".mpeg", ".vob", ".mts", ".m2ts", ".3gp", ".ogv"}
)

func extension(name string) string { return strings.ToLower(filepath.Ext(name)) }

// ContentType returns the type of a file for which a browser has given one. Browsers do not know
// every kind of video.
func ContentType(name, given string) string {
	given = strings.ToLower(given)
	if ext := extension(name); slices.Contains(videos, ext) && !strings.HasPrefix(given, "video/") && !strings.HasPrefix(given, "audio/") {
		return "video/" + ext[1:]
	}
	return given
}

// NeedsView reports whether pages should show something else than the file itself: the PDF of a
// document, and versions of a video for slower connections. Spreadsheets are left out, because
// they look bad when they are cut into pages. So are the videos that learners hand in, which
// hardly anybody opens.
func NeedsView(f store.File) bool {
	return isVideo(f) && f.CourseID == nil || slices.Contains(documents, extension(f.Name))
}

func isVideo(f store.File) bool { return strings.HasPrefix(f.ContentType, "video/") }

// Converter returns the kind of the view that a file needs, and the address of the service that
// makes it, which is empty if there is none.
func Converter(cfg config.Config, f store.File) (view, url string) {
	if isVideo(f) {
		return HLS, cfg.VideoURL
	}
	return PDF, cfg.OfficeURL
}

// AsPDF returns the PDF that belongs to a document. Its id follows from that of the document.
func AsPDF(f store.File) store.File {
	f.ID = uuid.NewSHA1(f.ID, []byte("pdf"))
	f.Name = strings.TrimSuffix(f.Name, filepath.Ext(f.Name)) + ".pdf"
	f.ContentType = "application/pdf"
	return f
}

var parts = regexp.MustCompile(`^(master\.m3u8|cover\.jpg|\d\.m3u8|\d\.mp4)$`)

// Part returns one of the files that belong to a video, if there can be one with this name.
func Part(f store.File, name string) (store.File, bool) {
	f.ID = uuid.NewSHA1(f.ID, []byte(name))
	f.Name = name
	f.ContentType = map[string]string{".m3u8": "application/vnd.apple.mpegurl", ".mp4": "video/mp4", ".jpg": "image/jpeg"}[filepath.Ext(name)]
	return f, parts.MatchString(name)
}
