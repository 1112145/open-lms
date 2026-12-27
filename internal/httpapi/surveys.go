package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/survey"
)

// answerSurvey stores what someone answered, which completes the lesson.
func (s *server) answerSurvey(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	in, err := decode[struct {
		// Anonymous is what the page has told the learner.
		Anonymous *bool
		Answers   survey.Answers
	}](r)
	if err != nil {
		return err
	}
	if in.Anonymous == nil || in.Answers == nil {
		return errInvalid
	}
	ctx := r.Context()
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		// Two clicks must not count twice.
		if _, err := q.LockEnrollment(ctx, store.LockEnrollmentParams{UserID: u.ID, CourseID: id}); err != nil {
			return err
		}
		course, lesson, err := openLesson(r, q, u.ID)
		if err != nil {
			return err
		}
		if lesson.Kind != "survey" {
			return errNotFound
		}
		l, err := q.PublishedLesson(ctx, store.PublishedLessonParams{CourseID: course, LessonID: lesson.ID})
		if err != nil {
			return err
		}
		var settings survey.Settings
		if err := json.Unmarshal(l.Settings, &settings); err != nil {
			return err
		}
		answers, ok := settings.Check(in.Answers)
		if !ok || lesson.Done || *in.Anonymous != settings.Anonymous {
			return errSurveyChanged
		}
		b, err := json.Marshal(answers)
		if err != nil {
			return err
		}
		p := store.AddSurveyResponseParams{ID: uuid.New(), CourseID: course, LessonID: lesson.ID, Answers: b}
		if !settings.Anonymous {
			if p.ID, err = uuid.NewV7(); err != nil {
				return err
			}
			now := time.Now()
			p.UserID, p.SubmittedAt = &u.ID, &now
		}
		if err := q.AddSurveyResponse(ctx, p); err != nil {
			return err
		}
		return c.CompleteLesson(ctx, u.ID, course, lesson.ID)
	})
	if err != nil {
		return err
	}
	return s.myCourse(w, r, u)
}

// eachResponse goes through everything that people answered to a survey.
func (s *server) eachResponse(ctx context.Context, course, lesson int64, use func(store.SurveyResponsesRow, survey.Answers) error) error {
	p := store.SurveyResponsesParams{CourseID: course, LessonID: lesson, BeforeID: uuid.Max, MaxRows: exportBatch}
	for {
		rows, err := s.q.SurveyResponses(ctx, p)
		if err != nil {
			return err
		}
		for _, row := range rows {
			var answers survey.Answers
			if err := json.Unmarshal(row.Answers, &answers); err != nil {
				return err
			}
			if err := use(row, answers); err != nil {
				return err
			}
		}
		if len(rows) < exportBatch {
			return nil
		}
		p.BeforeID = rows[len(rows)-1].ID
	}
}

func (s *server) surveyResults(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	rows, err := s.q.PublishedSurveys(r.Context(), c.ID)
	if err != nil {
		return err
	}
	type item struct {
		LessonID  int64           `json:"lesson_id"`
		Title     string          `json:"title"`
		Anonymous bool            `json:"anonymous"`
		Responses int             `json:"responses"`
		Questions []survey.Result `json:"questions"`
	}
	out := []item{}
	for _, row := range rows {
		var settings survey.Settings
		if err := json.Unmarshal(row.Settings, &settings); err != nil {
			return err
		}
		i := item{row.LessonID, row.Title, settings.Anonymous, 0, settings.Results()}
		err := s.eachResponse(r.Context(), c.ID, row.LessonID, func(a store.SurveyResponsesRow, answers survey.Answers) error {
			i.Responses++
			for q := range i.Questions {
				i.Questions[q].Add(survey.Response{Name: a.Name, SubmittedAt: a.SubmittedAt, Answers: answers})
			}
			return nil
		})
		if err != nil {
			return err
		}
		out = append(out, i)
	}
	return reply(w, http.StatusOK, map[string][]item{"surveys": out})
}

// exportSurvey writes one row for each response.
func (s *server) exportSurvey(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	lesson, err := pathID(r, "lesson")
	if err != nil {
		return err
	}
	l, err := s.q.PublishedLesson(r.Context(), store.PublishedLessonParams{CourseID: c.ID, LessonID: lesson})
	if err != nil {
		return err
	}
	if l.Kind != "survey" {
		return errNotFound
	}
	var settings survey.Settings
	if err := json.Unmarshal(l.Settings, &settings); err != nil {
		return err
	}
	out, err := download(w, r, "survey")
	if err != nil {
		return err
	}
	header := pick(u, []string{"Name", "Email", "Date"}, []string{"Họ tên", "Email", "Ngày"})
	if settings.Anonymous {
		header = nil
	}
	for _, q := range settings.Questions {
		header = append(header, q.Prompt)
	}
	err = out.Row(header)
	if err == nil {
		err = s.eachResponse(r.Context(), c.ID, lesson, func(a store.SurveyResponsesRow, answers survey.Answers) error {
			var row []any
			if !settings.Anonymous {
				row = []any{a.Name, a.Email, ""}
				if a.SubmittedAt != nil {
					row[2] = a.SubmittedAt.In(s.cfg.Location)
				}
			}
			for _, q := range settings.Questions {
				value := strings.Join(answers[q.ID], "; ")
				if n, err := strconv.Atoi(value); err == nil && q.Type == survey.Rating {
					// A number, so that a spreadsheet can calculate with it.
					row = append(row, n)
				} else {
					row = append(row, value)
				}
			}
			return out.Row(row...)
		})
	}
	if err == nil {
		err = out.Close()
	}
	if err != nil {
		brokenDownload(r, err)
	}
	return nil
}
