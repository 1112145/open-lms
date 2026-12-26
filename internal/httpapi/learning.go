package httpapi

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
)

func (s *server) myCourses(w http.ResponseWriter, r *http.Request, u store.User) error {
	rows, err := s.q.MyCourses(r.Context(), u.ID)
	if err != nil {
		return err
	}
	type item struct {
		ID          int64      `json:"id"`
		Title       string     `json:"title"`
		Description string     `json:"description"`
		LessonCount int32      `json:"lesson_count"`
		LessonsDone int32      `json:"lessons_done"`
		DueAt       *time.Time `json:"due_at"`
		CompletedAt *time.Time `json:"completed_at"`
		Category    string     `json:"category"`
	}
	out := []item{}
	for _, c := range rows {
		out = append(out, item(c))
	}
	return reply(w, http.StatusOK, map[string][]item{"courses": out})
}

type myLesson struct {
	ID           int64  `json:"id"`
	ChapterTitle string `json:"chapter_title"`
	Title        string `json:"title"`
	Kind         string `json:"kind"`
	Done         bool   `json:"done"`
	// Locked lessons open once every lesson before them is done.
	Locked bool `json:"locked"`
}

// outline returns the course as this learner sees it.
func outline(r *http.Request, q *store.Queries, user, course int64) (store.MyCourseRow, []myLesson, error) {
	c, err := q.MyCourse(r.Context(), store.MyCourseParams{UserID: user, CourseID: course})
	if err != nil {
		return c, nil, err
	}
	rows, err := q.MyLessons(r.Context(), store.MyLessonsParams{UserID: user, CourseID: course})
	if err != nil {
		return c, nil, err
	}
	lessons := []myLesson{}
	locked := false
	for _, l := range rows {
		// What someone has completed stays open, even when new lessons were added before it.
		lessons = append(lessons, myLesson{l.ID, l.ChapterTitle, l.Title, l.Kind, l.Done, locked && !l.Done})
		if c.Ordered && !l.Done {
			locked = true
		}
	}
	return c, lessons, nil
}

func (s *server) myCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	c, lessons, err := outline(r, s.q, u.ID, id)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, struct {
		ID           int64      `json:"id"`
		Title        string     `json:"title"`
		Description  string     `json:"description"`
		LastLessonID *int64     `json:"last_lesson_id"`
		DueAt        *time.Time `json:"due_at"`
		CompletedAt  *time.Time `json:"completed_at"`
		Lessons      []myLesson `json:"lessons"`
	}{c.ID, c.Title, c.Description, c.LastLessonID, c.DueAt, c.CompletedAt, lessons})
}

// openLesson checks that the learner has the course and has reached the lesson.
func openLesson(r *http.Request, q *store.Queries, user int64) (course, lesson int64, err error) {
	if course, err = pathID(r, "id"); err != nil {
		return
	}
	if lesson, err = pathID(r, "lesson"); err != nil {
		return
	}
	_, lessons, err := outline(r, q, user, course)
	if err != nil {
		return
	}
	for _, l := range lessons {
		if l.ID == lesson {
			if l.Locked {
				err = errLocked
			}
			return
		}
	}
	return course, lesson, errNotFound
}

func (s *server) myLesson(w http.ResponseWriter, r *http.Request, u store.User) error {
	course, lesson, err := openLesson(r, s.q, u.ID)
	if err != nil {
		return err
	}
	l, err := s.q.PublishedLesson(r.Context(), store.PublishedLessonParams{CourseID: course, LessonID: lesson})
	if err != nil {
		return err
	}
	// Remembered so that the learner can continue here next time.
	if err := s.q.SetLastLesson(r.Context(), store.SetLastLessonParams{UserID: u.ID, CourseID: course, LessonID: &lesson}); err != nil {
		return err
	}
	out := struct {
		ID       int64     `json:"id"`
		Title    string    `json:"title"`
		Kind     string    `json:"kind"`
		Body     string    `json:"body"`
		URL      string    `json:"url"`
		File     *fileInfo `json:"file"`
		MustPlay bool      `json:"must_play"`
	}{l.LessonID, l.Title, l.Kind, l.Body, l.Url, nil, l.MustPlay}
	if l.FileID != nil {
		out.File = &fileInfo{*l.FileID, l.FileName, l.ContentType}
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) completeLesson(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(r.Context(), s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.LockEnrollment(r.Context(), store.LockEnrollmentParams{UserID: u.ID, CourseID: id}); err != nil {
			return err
		}
		course, lesson, err := openLesson(r, q, u.ID)
		if err != nil {
			return err
		}
		n, err := q.CompleteLesson(r.Context(), store.CompleteLessonParams{UserID: u.ID, CourseID: course, LessonID: lesson})
		if err != nil || n == 0 {
			return err
		}
		return q.CountLesson(r.Context(), store.CountLessonParams{UserID: u.ID, CourseID: course})
	})
	if err != nil {
		return err
	}
	return s.myCourse(w, r, u)
}
