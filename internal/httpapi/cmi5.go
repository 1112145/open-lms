package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/1112145/open-lms/internal/cmi5"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
)

func unitID(value string) bool {
	id, err := strconv.ParseInt(value, 10, 64)
	return err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}

func (s *server) cmiUnit(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.cmiRequest(w, r, u, false)
}

func (s *server) cmiOutline(w http.ResponseWriter, r *http.Request, u store.User) error {
	return s.cmiRequest(w, r, u, true)
}

func (s *server) cmiRequest(w http.ResponseWriter, r *http.Request, u store.User, outline bool) error {
	cfg := s.cfg.Catapult
	if cfg.URL == "" {
		return errNotFound
	}
	id, lesson, err := s.toolLesson(r, u, "cmi5")
	if err != nil {
		return err
	}
	ctx := r.Context()
	params := store.CMI5UnitParams{CourseID: id, LessonID: lesson.ID, UserID: u.ID}
	unit, err := s.q.CMI5Unit(ctx, params)
	if err != nil {
		return err
	}
	if !unitID(unit.Url) {
		return errInvalid
	}
	name := fmt.Sprintf("%s/%d/%d/%d/%s/%s", s.cfg.BaseURL, u.ID, id, lesson.ID, unit.Url, unit.AssignedAt.UTC().Format(time.RFC3339Nano))
	reg := uuid.NewSHA1(uuid.NameSpaceURL, []byte(name)).String()
	player, err := cmi5.Connect(ctx, cfg)
	if err != nil {
		return apiError{502, "player_unavailable"}
	}
	if outline {
		titles, err := player.Titles(ctx, unit.Url, u.Locale)
		if err != nil {
			return apiError{502, "player_unavailable"}
		}
		return reply(w, 200, map[string][]string{"titles": titles})
	}
	if r.Method == "GET" {
		index := 0
		if arg := r.URL.Query().Get("unit"); arg != "" {
			index, err = strconv.Atoi(arg)
			if err != nil || index < 0 || index > 9999 {
				return errInvalid
			}
		}
		address, err := player.Launch(ctx, unit.Url, index, reg, s.cfg.BaseURL, strconv.FormatInt(u.ID, 10))
		if err != nil {
			return apiError{502, "player_unavailable"}
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, address, http.StatusSeeOther)
		return nil
	}
	done, err := player.Satisfied(ctx, reg)
	if err != nil {
		return apiError{502, "player_unavailable"}
	}
	if done {
		err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
			if _, err := q.LockEnrollment(ctx, store.LockEnrollmentParams{UserID: u.ID, CourseID: id}); err != nil {
				return err
			}
			if _, _, err := openLesson(r, q, u.ID); err != nil {
				return err
			}
			current, err := q.CMI5Unit(ctx, params)
			if err != nil {
				return err
			}
			if current.Url != unit.Url || !current.AssignedAt.Equal(unit.AssignedAt) {
				return errInvalid
			}
			return c.CompleteLesson(ctx, u.ID, id, lesson.ID)
		})
		if err != nil {
			return err
		}
	}
	return reply(w, 200, map[string]bool{"completed": done})
}
