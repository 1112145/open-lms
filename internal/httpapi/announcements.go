package httpapi

import (
	"context"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/jobs"
)

type announcement struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	EndsAt    time.Time `json:"ends_at"`
	// Everybody and Groups say whom it is for. Only administrators see them. Without both, the
	// groups have been deleted.
	Everybody bool       `json:"everybody,omitempty"`
	Groups    []groupRef `json:"groups,omitempty"`
}

type groupRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// toAnnouncements returns what the user may see of them.
func toAnnouncements(ctx context.Context, q *store.Queries, u store.User, rows ...store.Announcement) ([]announcement, error) {
	manage := auth.Role(u.Role).Can(auth.ManageAnnouncements)
	var ids []int64
	for _, a := range rows {
		ids = append(ids, a.GroupIds...)
	}
	var groups []store.GroupsByIDRow
	if manage && len(ids) > 0 {
		var err error
		if groups, err = q.GroupsByID(ctx, store.GroupsByIDParams{BranchID: u.BranchID, Ids: ids}); err != nil {
			return nil, err
		}
	}
	out := []announcement{}
	for _, row := range rows {
		a := announcement{ID: row.ID, Title: row.Title, Body: row.Body, CreatedAt: row.CreatedAt, EndsAt: row.EndsAt, Everybody: manage && len(row.GroupIds) == 0}
		for _, g := range groups {
			if slices.Contains(row.GroupIds, g.ID) {
				a.Groups = append(a.Groups, groupRef(g))
			}
		}
		out = append(out, a)
	}
	return out, nil
}

func (s *server) myAnnouncements(w http.ResponseWriter, r *http.Request, u store.User) error {
	rows, err := s.q.MyAnnouncements(r.Context(), store.MyAnnouncementsParams{BranchID: u.BranchID, UserID: u.ID})
	if err != nil {
		return err
	}
	type item struct {
		ID        int64     `json:"id"`
		Title     string    `json:"title"`
		Body      string    `json:"body"`
		CreatedAt time.Time `json:"created_at"`
	}
	out := []item{}
	for _, a := range rows {
		out = append(out, item(a))
	}
	return reply(w, http.StatusOK, map[string][]item{"announcements": out})
}

func (s *server) closeAnnouncement(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := s.q.CloseAnnouncement(r.Context(), store.CloseAnnouncementParams{ID: id, BranchID: u.BranchID, UserID: u.ID}); err != nil {
		return err
	}
	return noContent(w)
}

// listAnnouncements also has those that are over. Administrators see all of them, everybody
// else only what is for them.
func (s *server) listAnnouncements(w http.ResponseWriter, r *http.Request, u store.User) error {
	before, err := queryID(r, "before", math.MaxInt64)
	if err != nil {
		return err
	}
	const perPage = 20
	p := store.ListAnnouncementsParams{BranchID: u.BranchID, BeforeID: before, MaxRows: perPage + 1}
	if !auth.Role(u.Role).Can(auth.ManageAnnouncements) {
		p.UserID = &u.ID
	}
	rows, err := s.q.ListAnnouncements(r.Context(), p)
	if err != nil {
		return err
	}
	out := struct {
		Announcements []announcement `json:"announcements"`
		Next          *int64         `json:"next"`
	}{}
	if len(rows) > perPage {
		rows = rows[:perPage]
		out.Next = &rows[perPage-1].ID
	}
	if out.Announcements, err = toAnnouncements(r.Context(), s.q, u, rows...); err != nil {
		return err
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) getAnnouncement(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	row, err := s.q.Announcement(r.Context(), store.AnnouncementParams{ID: id, BranchID: u.BranchID})
	if err != nil {
		return err
	}
	out, err := toAnnouncements(r.Context(), s.q, u, row)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, out[0])
}

type announcementInput struct {
	Title, Body string
	GroupIDs    []int64   `json:"group_ids"`
	EndsAt      time.Time `json:"ends_at"`
	// Email also sends it to everybody whom it is for.
	Email bool
}

func (in *announcementInput) check(ctx context.Context, q *store.Queries, branch int64) error {
	title, ok := cleanName(in.Title)
	in.Title, in.Body = title, strings.TrimSpace(in.Body)
	if !ok || in.EndsAt.IsZero() || in.GroupIDs == nil || utf8.RuneCountInString(in.Body) > 10_000 || strings.Contains(in.Body, "\x00") {
		return errInvalid
	}
	slices.Sort(in.GroupIDs)
	in.GroupIDs = slices.Compact(in.GroupIDs)
	groups, err := q.GroupsByID(ctx, store.GroupsByIDParams{BranchID: branch, Ids: in.GroupIDs})
	if err == nil && len(groups) != len(in.GroupIDs) {
		return errInvalid
	}
	return err
}

func (s *server) createAnnouncement(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[announcementInput](r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var out []announcement
	err = s.tx(r, func(q *store.Queries, tx pgx.Tx) error {
		if err := in.check(ctx, q, u.BranchID); err != nil {
			return err
		}
		row, err := q.CreateAnnouncement(ctx, store.CreateAnnouncementParams{BranchID: u.BranchID, Title: in.Title, Body: in.Body, GroupIds: in.GroupIDs, EndsAt: in.EndsAt})
		if err != nil {
			return err
		}
		if in.Email {
			if err := s.sendAnnouncement(ctx, q, tx, row.ID); err != nil {
				return err
			}
		}
		if err := logEvent(ctx, q, u, "announcement.created", in.Title, nil); err != nil {
			return err
		}
		out, err = toAnnouncements(ctx, q, u, row)
		return err
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, out[0])
}

func (s *server) sendAnnouncement(ctx context.Context, q *store.Queries, tx pgx.Tx, id int64) error {
	readers, err := q.AnnouncementReaders(ctx, id)
	if err != nil || len(readers) == 0 {
		return err
	}
	emails := make([]river.InsertManyParams, len(readers))
	for i, user := range readers {
		emails[i].Args = jobs.AnnouncementEmailArgs{AnnouncementID: id, UserID: user}
	}
	_, err = s.jobs.InsertManyTx(ctx, tx, emails)
	return err
}

func (s *server) updateAnnouncement(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	in, err := decode[announcementInput](r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var out []announcement
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if err := in.check(ctx, q, u.BranchID); err != nil {
			return err
		}
		row, err := q.UpdateAnnouncement(ctx, store.UpdateAnnouncementParams{ID: id, BranchID: u.BranchID, Title: in.Title, Body: in.Body, GroupIds: in.GroupIDs, EndsAt: in.EndsAt})
		if err != nil {
			return err
		}
		if err := logEvent(ctx, q, u, "announcement.changed", in.Title, nil); err != nil {
			return err
		}
		out, err = toAnnouncements(ctx, q, u, row)
		return err
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, out[0])
}

func (s *server) deleteAnnouncement(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		title, err := q.DeleteAnnouncement(r.Context(), store.DeleteAnnouncementParams{ID: id, BranchID: u.BranchID})
		if err != nil {
			return err
		}
		return logEvent(r.Context(), q, u, "announcement.deleted", title, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}
