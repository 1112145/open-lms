package httpapi

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/config"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/openvod"
)

// videoLibrary returns the library of Open VOD whose videos a branch can show, or an empty one.
func (s *server) videoLibrary(ctx context.Context, branch int64) (config.OpenVOD, error) {
	c := s.cfg.OpenVOD
	if c.URL == "" {
		return config.OpenVOD{}, nil
	}
	id, err := s.q.BranchBySlug(ctx, c.Branch)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && id != branch) {
		return config.OpenVOD{}, nil
	}
	return c, err
}

// playerURL returns the address with which this person can play the video of a lesson for some
// time. It is empty for lessons without a video of Open VOD. Only call it for people who may see
// the lesson.
func (s *server) playerURL(ctx context.Context, u store.User, kind, address string) (string, error) {
	if kind != "embed" || address == "" {
		return "", nil
	}
	library, err := s.videoLibrary(ctx, u.BranchID)
	if err != nil {
		return "", err
	}
	return openvod.Sign(library, address, openvod.Viewer{ID: u.ID, Watermark: u.Email, Language: u.Locale}, time.Now())
}
