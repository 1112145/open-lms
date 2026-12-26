package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/files"
)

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
