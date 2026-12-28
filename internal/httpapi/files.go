package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/files"
	"github.com/1112145/open-lms/internal/jobs"
	"github.com/1112145/open-lms/internal/subtitle"
)

type fileInfo struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	// View is what pages show instead of the file itself, see package files. Often empty.
	View string `json:"view"`
}

func (s *server) fileInfo(f store.File) fileInfo {
	out := fileInfo{ID: f.ID, Name: f.Name, ContentType: f.ContentType}
	// Without a converter there is nothing to wait for.
	if _, converter := files.Converter(s.cfg, f); f.View != nil && (*f.View != files.Waiting || converter != "") {
		out.View = *f.View
	}
	return out
}

// createFile announces an upload. The browser then sends the file to the returned address and
// calls finishFile.
func (s *server) createFile(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.announceFile(w, r, u, nil)
}

// announceFile creates a file. If it is for the work of a learner, it belongs to a course.
func (s *server) announceFile(w http.ResponseWriter, r *http.Request, u store.User, course *int64) error {
	in, err := decode[struct {
		Name        string
		ContentType string `json:"content_type"`
		Size        int64
	}](r)
	if err != nil {
		return err
	}
	name, ok := cleanName(in.Name)
	if !ok || in.Size < 1 || len(in.ContentType) > 200 || strings.Contains(in.ContentType, "\x00") {
		return errInvalid
	}
	if in.Size > s.cfg.MaxUploadBytes {
		return errTooLarge
	}
	f, err := s.q.CreateFile(r.Context(), store.CreateFileParams{BranchID: u.BranchID, UploadedBy: u.ID,
		Name: name, ContentType: files.ContentType(name, in.ContentType), Size: in.Size, CourseID: course})
	if err != nil {
		return err
	}
	target, err := s.storage.UploadTarget(r.Context(), f)
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, map[string]any{"id": f.ID, "upload": target})
}

func (s *server) file(r *http.Request, u store.User) (store.File, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return store.File{}, errNotFound
	}
	return s.q.AnyFileInBranch(r.Context(), store.AnyFileInBranchParams{ID: id, BranchID: u.BranchID})
}

// ownUpload returns a file that this user is still uploading.
func (s *server) ownUpload(r *http.Request, u store.User) (store.File, error) {
	f, err := s.file(r, u)
	if err == nil && (f.Ready || f.UploadedBy != u.ID) {
		err = errNotFound
	}
	return f, err
}

// saveFile receives a file, or a part of one, when files are kept on local disk. With S3,
// browsers send files to that service instead.
func (s *server) saveFile(w http.ResponseWriter, r *http.Request, u store.User) error {
	disk, ok := s.storage.(*files.Disk)
	if !ok {
		return errNotFound
	}
	f, err := s.ownUpload(r, u)
	if err != nil {
		return err
	}
	offset, err := queryID(r, "offset", 0)
	if err != nil {
		return err
	}
	if offset < 0 || offset >= f.Size {
		return errInvalid
	}
	deadline := time.Now().Add(6 * time.Hour)
	c := http.NewResponseController(w)
	if err := errors.Join(c.SetReadDeadline(deadline), c.SetWriteDeadline(deadline)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	err = disk.Save(f, offset, http.MaxBytesReader(w, r.Body, f.Size-offset))
	var tooLong *http.MaxBytesError
	if errors.Is(err, files.ErrMissingPart) || errors.As(err, &tooLong) {
		return errUploadFailed
	}
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) finishFile(w http.ResponseWriter, r *http.Request, u store.User) error {
	f, err := s.ownUpload(r, u)
	if err != nil {
		return err
	}
	size, err := s.storage.Size(r.Context(), f.ID)
	if err != nil || size != f.Size {
		return errors.Join(errUploadFailed, err)
	}
	if f.CourseID == nil && subtitle.Is(f.Name) {
		// Authors find out at once whether they have chosen the right file.
		if _, err := s.subtitles(r, f); err != nil {
			return err
		}
	}
	var view *string
	if files.NeedsView(f) {
		view = new(files.Waiting)
	}
	err = s.tx(r, func(q *store.Queries, tx pgx.Tx) error {
		if f, err = q.SetFileReady(r.Context(), store.SetFileReadyParams{ID: f.ID, View: view}); err != nil || f.CourseID != nil {
			// What learners upload has to wait until it is handed in.
			return err
		}
		return jobs.AddViews(r.Context(), tx, s.jobs, s.cfg, f)
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, s.fileInfo(f))
}

// readableFile is open to everyone signed in to the branch. Ids are random, so people can only
// open files that a lesson has shown them. What a learner hands in is only for that learner and
// the people who can edit the course.
func (s *server) readableFile(r *http.Request, u store.User) (store.File, error) {
	f, err := s.file(r, u)
	if err == nil && !f.Ready {
		err = errNotFound
	}
	if err != nil || f.CourseID == nil || f.UploadedBy == u.ID {
		return f, err
	}
	c, err := s.q.CourseInBranch(r.Context(), store.CourseInBranchParams{ID: *f.CourseID, BranchID: u.BranchID})
	if err == nil && !mayEdit(u, c) {
		err = errNotFound
	}
	return f, err
}

func (s *server) getFile(w http.ResponseWriter, r *http.Request, u store.User) error {
	f, err := s.readableFile(r, u)
	if err != nil {
		return err
	}
	return s.serveFile(w, r, f)
}

// getFileInfo lets a page find out when there is something to show.
func (s *server) getFileInfo(w http.ResponseWriter, r *http.Request, u store.User) error {
	f, err := s.readableFile(r, u)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, s.fileInfo(f))
}

// getFilePDF returns the PDF of a document.
func (s *server) getFilePDF(w http.ResponseWriter, r *http.Request, u store.User) error {
	f, err := s.readableFile(r, u)
	if err != nil {
		return err
	}
	if f.View == nil || *f.View != files.PDF {
		return errNotFound
	}
	return s.serveFile(w, r, files.AsPDF(f))
}

// getFilePart returns a part of a video that can be played in several qualities.
func (s *server) getFilePart(w http.ResponseWriter, r *http.Request, u store.User) error {
	f, err := s.readableFile(r, u)
	if err != nil {
		return err
	}
	part, ok := files.Part(f, r.PathValue("part"))
	if !ok || f.View == nil || *f.View != files.HLS {
		return errNotFound
	}
	if !strings.HasSuffix(part.Name, ".m3u8") {
		return s.serveFile(w, r, part)
	}
	// The addresses in a list are relative to its own, so it cannot come from the storage service.
	list, err := s.storage.Open(r.Context(), part.ID)
	if err != nil {
		return err
	}
	defer list.Close()
	w.Header().Set("Content-Type", part.ContentType)
	w.Header().Set("Cache-Control", fileCache)
	_, err = io.Copy(w, list)
	return err
}

// The contents of a file never change.
const fileCache = "private, max-age=86400"

func (s *server) serveFile(w http.ResponseWriter, r *http.Request, f store.File) error {
	h := w.Header()
	h.Set("Cache-Control", fileCache)
	// Lets our own pages show PDF files, and stops a file from running anything.
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'; style-src 'unsafe-inline'; img-src 'self'; media-src 'self'; object-src 'self'")
	// Large files may take longer than ordinary answers.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(6 * time.Hour))
	return s.storage.Serve(w, r, f)
}
