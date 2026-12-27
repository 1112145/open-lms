package files

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/1112145/open-lms/internal/db/store"
)

// What pages show instead of a file, in the column "view".
const (
	// Waiting means that the worker still has to make it. Until then people can download the file.
	Waiting = "waiting"
	// Failed means that it cannot be made, for example because the file is damaged.
	Failed = "failed"
	PDF    = "pdf"
)

var documents = []string{".doc", ".docx", ".docm", ".odt", ".rtf", ".ppt", ".pptx", ".pptm", ".pps", ".ppsx", ".odp"}

// IsDocument reports whether pages can show a file only as a PDF. Spreadsheets are left out,
// because they look bad when they are cut into pages.
func IsDocument(name string) bool {
	return slices.Contains(documents, strings.ToLower(filepath.Ext(name)))
}

// AsPDF returns the PDF that belongs to a document. Its id follows from that of the document.
func AsPDF(f store.File) store.File {
	f.ID = uuid.NewSHA1(f.ID, []byte("pdf"))
	f.Name = strings.TrimSuffix(f.Name, filepath.Ext(f.Name)) + ".pdf"
	f.ContentType = "application/pdf"
	return f
}
