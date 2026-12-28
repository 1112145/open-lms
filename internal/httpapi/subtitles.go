package httpapi

import (
	"io"
	"net/http"
	"regexp"

	"github.com/google/uuid"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/subtitle"
)

// recording has the settings of a lesson with a video. Pages show the subtitles in it.
type recording struct {
	Subtitles []subtitles `json:"subtitles"`
}

type subtitles struct {
	Language string    `json:"language"`
	FileID   uuid.UUID `json:"file_id"`
	Name     string    `json:"name"`
}

var languageTag = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$`)

// checkSubtitles accepts one file for every language, and fills in the names.
func (s *server) checkSubtitles(r *http.Request, u store.User, list []subtitles) error {
	if len(list) > 20 {
		return errInvalid
	}
	seen := map[string]bool{}
	for i, t := range list {
		if !languageTag.MatchString(t.Language) || seen[t.Language] {
			return errInvalid
		}
		seen[t.Language] = true
		f, err := s.q.FileInBranch(r.Context(), store.FileInBranchParams{ID: t.FileID, BranchID: u.BranchID})
		if err != nil {
			return err
		}
		if !f.Ready || !subtitle.Is(f.Name) {
			return errInvalid
		}
		list[i].Name = f.Name
	}
	return nil
}

// getSubtitles returns the texts for a video in the format that browsers understand. They accept
// these only from the site itself.
func (s *server) getSubtitles(w http.ResponseWriter, r *http.Request, u store.User) error {
	f, err := s.readableFile(r, u)
	if err != nil {
		return err
	}
	if !subtitle.Is(f.Name) {
		return errNotFound
	}
	text, err := s.subtitles(r, f)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", fileCache)
	_, err = w.Write(text)
	return err
}

func (s *server) subtitles(r *http.Request, f store.File) ([]byte, error) {
	file, err := s.storage.Open(r.Context(), f.ID)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	text, err := io.ReadAll(io.LimitReader(file, subtitle.MaxSize+1))
	if err != nil {
		return nil, err
	}
	if len(text) > subtitle.MaxSize {
		return nil, errBadSubtitles
	}
	if text, err = subtitle.WebVTT(text); err != nil {
		return nil, errBadSubtitles
	}
	return text, nil
}
