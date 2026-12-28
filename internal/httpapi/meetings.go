package httpapi

import (
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/meeting"
)

type liveSession struct {
	ID       int64     `json:"id"`
	CourseID int64     `json:"course_id"`
	Title    string    `json:"title"`
	StartsAt time.Time `json:"starts_at"`
	Minutes  int32     `json:"minutes"`
	Provider string    `json:"provider"`
	JoinURL  string    `json:"join_url"`
	Attended bool      `json:"attended"`
}

func (s *server) myMeetings(w http.ResponseWriter, r *http.Request, u store.User) error {
	ctx := r.Context()
	rows, err := s.q.MyMeetings(ctx, u.ID)
	if err != nil {
		return err
	}
	meetings := []liveSession{}
	if len(rows) > 0 {
		courses, err := s.q.MyCourses(ctx, u.ID)
		if err != nil {
			return err
		}
		paths, err := s.q.MyPaths(ctx, u.ID)
		if err != nil {
			return err
		}
		locked := enroll.Waiting(courses, paths)
		for _, m := range rows {
			if len(locked[m.CourseID]) == 0 {
				meetings = append(meetings, liveSession{m.ID, m.CourseID, m.Title, m.StartsAt, m.Minutes, m.Provider, m.JoinUrl, m.Attended})
			}
		}
	}
	return reply(w, 200, map[string]any{"meetings": meetings})
}

func (s *server) meetings(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	if c.PublishedAt == nil {
		return errNotPublished
	}
	ctx := r.Context()
	if r.Method == "DELETE" {
		id, err := pathID(r, "meeting")
		if err != nil {
			return err
		}
		err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
			n, err := q.RemoveMeeting(ctx, store.RemoveMeetingParams{ID: id, CourseID: c.ID})
			if err != nil {
				return err
			}
			if n == 0 {
				return errNotFound
			}
			return logEvent(ctx, q, u, "meeting.removed", c.Title, nil)
		})
		if err != nil {
			return err
		}
		return noContent(w)
	}
	providers := []string{"link"}
	if len(s.cfg.Organizers) > 0 {
		branch, err := s.q.BranchBySlug(ctx, s.cfg.MeetingBranch)
		if err != nil {
			return err
		}
		if branch == u.BranchID {
			for _, p := range s.cfg.Organizers {
				providers = append(providers, p.Service)
			}
		}
	}
	if r.Method == "GET" {
		rows, err := s.q.Schedule(ctx, c.ID)
		if err != nil {
			return err
		}
		meetings := []liveSession{}
		for _, m := range rows {
			meetings = append(meetings, liveSession{m.ID, c.ID, m.Title, m.StartsAt, m.Minutes, m.Provider, m.JoinUrl, false})
		}
		return reply(w, 200, map[string]any{"meetings": meetings, "providers": providers})
	}
	in, err := decode[struct {
		Title, Provider string
		StartsAt        time.Time `json:"starts_at"`
		Minutes         int32
		JoinURL         string `json:"join_url"`
	}](r)
	title, ok := cleanName(in.Title)
	if err != nil || !ok || in.StartsAt.Before(time.Now()) || in.Minutes < 1 || in.Minutes > 1440 || !slices.Contains(providers, in.Provider) {
		return errInvalid
	}
	if in.Provider != "link" {
		for _, p := range s.cfg.Organizers {
			if p.Service != in.Provider {
				continue
			}
			in.JoinURL, err = meeting.Create(ctx, p, title, in.StartsAt, in.Minutes)
			if err != nil {
				return apiError{502, "meeting_provider"}
			}
		}
	}
	if !meeting.ValidLink(in.JoinURL) {
		return errBadURL
	}
	var id int64
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		id, err = q.ScheduleMeeting(ctx, store.ScheduleMeetingParams{CourseID: c.ID, Title: title, StartsAt: in.StartsAt, Minutes: in.Minutes, Provider: in.Provider, JoinUrl: in.JoinURL})
		if err != nil {
			return err
		}
		return logEvent(ctx, q, u, "meeting.created", title, nil)
	})
	if err != nil {
		return err
	}
	return reply(w, 201, map[string]int64{"id": id})
}

func (s *server) attendance(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	id, err := pathID(r, "meeting")
	if err != nil {
		return err
	}
	ctx := r.Context()
	if r.Method == "GET" {
		after, err := queryID(r, "after", 0)
		if err != nil {
			return err
		}
		rows, err := s.q.MeetingRoster(ctx, store.MeetingRosterParams{CourseID: c.ID, ID: id, AfterID: after})
		if err != nil {
			return err
		}
		type attendee struct {
			ID      int64  `json:"id"`
			Name    string `json:"name"`
			Present bool   `json:"present"`
		}
		list := []attendee{}
		var next *int64
		if len(rows) > 50 {
			rows = rows[:50]
			next = &rows[49].ID
		}
		for _, row := range rows {
			list = append(list, attendee(row))
		}
		return reply(w, 200, map[string]any{"learners": list, "next": next})
	}
	in, err := decode[struct {
		ID      int64
		Present *bool
	}](r)
	if err != nil || in.Present == nil {
		return errInvalid
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		var n int64
		if *in.Present {
			n, err = q.MarkPresent(ctx, store.MarkPresentParams{CourseID: c.ID, MeetingID: id, UserID: in.ID})
		} else {
			n, err = q.MarkAbsent(ctx, store.MarkAbsentParams{CourseID: c.ID, MeetingID: id, UserID: in.ID})
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		return logEvent(ctx, q, u, "attendance.changed", c.Title, details{"meeting": id, "user": in.ID, "present": *in.Present})
	})
	if err != nil {
		return err
	}
	return noContent(w)
}
