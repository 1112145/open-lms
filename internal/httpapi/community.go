package httpapi

import (
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/auth"
	"github.com/1112145/open-lms/internal/db/store"
)

func (s *server) setRankings(w http.ResponseWriter, r *http.Request, u store.User) error {
	in, err := decode[struct{ Enabled *bool }](r)
	if err != nil || in.Enabled == nil {
		return errInvalid
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if err := q.SetRankings(r.Context(), store.SetRankingsParams{ID: u.BranchID, Enabled: *in.Enabled}); err != nil {
			return err
		}
		action := "rankings.hidden"
		if *in.Enabled {
			action = "rankings.shown"
		}
		return logEvent(r.Context(), q, u, action, "", nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) profile(w http.ResponseWriter, r *http.Request, u store.User) error {
	ctx := r.Context()
	enabled, err := s.q.RankingsEnabled(ctx, u.BranchID)
	if err != nil {
		return err
	}
	type score struct {
		Name     string `json:"name"`
		Finished int32  `json:"finished"`
		Points   int32  `json:"points"`
		Place    int32  `json:"place"`
		Mine     bool   `json:"mine"`
	}
	leaders := []score{}
	if enabled {
		rows, err := s.q.Rankings(ctx, store.RankingsParams{BranchID: u.BranchID, UserID: u.ID})
		if err != nil {
			return err
		}
		for _, row := range rows {
			leaders = append(leaders, score{row.Name, row.Finished, row.Points, row.Place, row.ID == u.ID})
		}
	}
	rows, err := s.q.MySkills(ctx, store.MySkillsParams{UserID: u.ID, Role: u.Role})
	if err != nil {
		return err
	}
	type skill struct {
		Name    string      `json:"name"`
		Earned  bool        `json:"earned"`
		Courses []courseRef `json:"courses"`
	}
	skills := []skill{}
	for _, row := range rows {
		if len(skills) == 0 || skills[len(skills)-1].Name != row.Skill {
			skills = append(skills, skill{row.Skill, row.Earned, []courseRef{}})
		}
		last := &skills[len(skills)-1]
		if row.Earned == last.Earned {
			last.Courses = append(last.Courses, courseRef{row.CourseID, row.Title})
		}
	}
	return reply(w, 200, map[string]any{"enabled": enabled, "leaders": leaders, "skills": skills})
}

type skillLink struct {
	Skill string   `json:"skill"`
	Roles []string `json:"roles"`
}

func (s *server) courseSkills(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if r.Method == "GET" {
		rows, err := s.q.CourseSkills(ctx, c.ID)
		if err != nil {
			return err
		}
		links := []skillLink{}
		for _, row := range rows {
			links = append(links, skillLink(row))
		}
		return reply(w, 200, map[string]any{"skills": links})
	}
	in, err := decode[struct{ Skills *[]skillLink }](r)
	if err != nil || in.Skills == nil || len(*in.Skills) > 30 {
		return errInvalid
	}
	seen := map[string]bool{}
	for i, link := range *in.Skills {
		name, ok := cleanName(link.Skill)
		if !ok || seen[strings.ToLower(name)] || len(link.Roles) == 0 || len(link.Roles) > 3 {
			return errInvalid
		}
		seen[strings.ToLower(name)] = true
		(*in.Skills)[i].Skill = name
		for _, role := range link.Roles {
			if !auth.Role(role).Valid() {
				return errInvalid
			}
		}
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if _, err := q.LockCourse(ctx, c.ID); err != nil {
			return err
		}
		if err := q.ClearCourseSkills(ctx, c.ID); err != nil {
			return err
		}
		for _, link := range *in.Skills {
			if err := q.AddCourseSkill(ctx, store.AddCourseSkillParams{CourseID: c.ID, Skill: link.Skill, Roles: link.Roles}); err != nil {
				return err
			}
		}
		return logEvent(ctx, q, u, "skills.changed", c.Title, nil)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// Only enrolled people who have reached the course and its editors can read the forum.
func (s *server) posts(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	c, err := s.q.CourseInBranch(ctx, store.CourseInBranchParams{ID: id, BranchID: u.BranchID})
	if err != nil {
		return err
	}
	if c.PublishedAt == nil {
		return errNotFound
	}
	moderator := mayEdit(u, c)
	var completed bool
	if !moderator {
		o, err := readOutline(r.Context(), s.q, u.ID, id)
		if err != nil {
			return err
		}
		if len(o.waitsFor) > 0 {
			return errCourseLocked
		}
		completed = o.CompletedAt != nil
	}
	switch r.Method {
	case "DELETE":
		post, err := pathID(r, "post")
		if err != nil {
			return err
		}
		err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
			n, err := q.RemovePost(ctx, store.RemovePostParams{ID: post, CourseID: id, AuthorID: u.ID, Moderator: moderator})
			if err != nil {
				return err
			}
			if n == 0 {
				return errNotFound
			}
			return logEvent(ctx, q, u, "post.removed", c.PublishedTitle, details{"post": post})
		})
		if err != nil {
			return err
		}
		return noContent(w)
	case "POST":
		in, err := decode[struct {
			Body      string
			Rating    int32
			LearnerID *int64 `json:"learner_id"`
		}](r)
		body := strings.TrimSpace(in.Body)
		if err != nil || utf8.RuneCountInString(body) > 3000 || strings.ContainsRune(body, 0) || (body == "" && in.Rating == 0) {
			return errInvalid
		}
		if in.Rating != 0 && (!completed || in.Rating < 1 || in.Rating > 5 || in.LearnerID != nil) {
			return errInvalid
		}
		if in.LearnerID != nil {
			if !moderator && *in.LearnerID != u.ID {
				return errNotFound
			}
			if _, err := s.q.MyCourse(ctx, store.MyCourseParams{CourseID: id, UserID: *in.LearnerID}); err != nil {
				return err
			}
		}
		if err := s.q.AddPost(ctx, store.AddPostParams{CourseID: id, AuthorID: u.ID, LearnerID: in.LearnerID, Body: body, Rating: in.Rating}); err != nil {
			return err
		}
		return noContent(w)
	}
	before, err := queryID(r, "before", math.MaxInt64)
	if err != nil {
		return err
	}
	rows, err := s.q.CoursePosts(ctx, store.CoursePostsParams{CourseID: id, BeforeID: before, Viewer: u.ID, Moderator: moderator})
	if err != nil {
		return err
	}
	stars, err := s.q.CourseStars(ctx, id)
	if err != nil {
		return err
	}
	type entry struct {
		ID      int64     `json:"id"`
		Name    string    `json:"name"`
		Time    time.Time `json:"time"`
		Body    string    `json:"body"`
		Rating  int32     `json:"rating"`
		Private *int64    `json:"learner_id"`
		Learner string    `json:"learner"`
		Mine    bool      `json:"mine"`
	}
	var next *int64
	if len(rows) > 50 {
		rows = rows[:50]
		next = &rows[49].ID
	}
	list := []entry{}
	for _, p := range rows {
		list = append(list, entry{p.ID, p.Name, p.CreatedAt, p.Body, p.Rating, p.LearnerID, p.Learner, p.AuthorID == u.ID})
	}
	return reply(w, 200, map[string]any{"posts": list, "moderator": moderator, "can_rate": completed, "stars": stars.Stars, "reviews": stars.Reviews, "next": next, "me": u.ID})
}
