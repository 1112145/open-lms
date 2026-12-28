package httpapi

import (
	"errors"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
)

func (s *server) device(w http.ResponseWriter, r *http.Request, u store.User) error {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "DELETE" {
		if err := s.q.UnpairReader(r.Context(), u.ID); err != nil {
			return err
		}
		return noContent(w)
	}
	cookie, err := r.Cookie(s.cookie("", 0).Name)
	if err != nil {
		return errUnauthorized
	}
	token, hash := auth.NewToken()
	if err := s.q.PairReader(r.Context(), store.PairReaderParams{UserID: u.ID, TokenHash: hash, SessionHash: auth.HashToken(cookie.Value)}); err != nil {
		return err
	}
	return reply(w, 201, map[string]string{"token": token})
}

// Reader tokens never authenticate a browser session or grant authoring access.
func (s *server) mobileUser(next handler) handler {
	return func(w http.ResponseWriter, r *http.Request, _ store.User) error {
		w.Header().Set("Cache-Control", "no-store")
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") || len(token) != 43 {
			return errUnauthorized
		}
		branch, err := s.q.BranchForHost(r.Context(), requestHost(r))
		if err != nil {
			return err
		}
		row, err := s.q.Reader(r.Context(), store.ReaderParams{TokenHash: auth.HashToken(token), BranchID: branch})
		if errors.Is(err, pgx.ErrNoRows) {
			return errUnauthorized
		}
		if err != nil {
			return err
		}
		return next(w, r, row.User)
	}
}

func revision(p store.OfflinePageRow) string {
	return p.AssignedAt.UTC().Format(time.RFC3339Nano) + "/" + p.PublishedAt.UTC().Format(time.RFC3339Nano)
}

func (s *server) downloadPage(w http.ResponseWriter, r *http.Request, u store.User) error {
	course, l, err := openLesson(r, s.q, u.ID)
	if err != nil {
		return err
	}
	p, err := s.q.OfflinePage(r.Context(), store.OfflinePageParams{CourseID: course, UserID: u.ID, LessonID: l.ID})
	if err != nil {
		return err
	}
	body := strings.NewReplacer("</p>", "\n", "<br>", "\n", "</li>", "\n", "</h2>", "\n", "</h3>", "\n").Replace(p.Body)
	return reply(w, 200, map[string]any{"course": course, "lesson": l.ID, "title": p.Title, "text": html.UnescapeString(plain.Sanitize(body)), "revision": revision(p), "done": l.Done})
}

func (s *server) syncPage(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct{ Revision string }](r)
	if err != nil || in.Revision == "" {
		return errInvalid
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		if _, err := q.LockEnrollment(r.Context(), store.LockEnrollmentParams{CourseID: id, UserID: u.ID}); err != nil {
			return err
		}
		course, l, err := openLesson(r, q, u.ID)
		if err != nil {
			return err
		}
		p, err := q.OfflinePage(r.Context(), store.OfflinePageParams{CourseID: course, UserID: u.ID, LessonID: l.ID})
		if err != nil {
			return err
		}
		if revision(p) != in.Revision {
			return apiError{409, "outdated_page"}
		}
		return c.CompleteLesson(r.Context(), u.ID, course, l.ID)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}
