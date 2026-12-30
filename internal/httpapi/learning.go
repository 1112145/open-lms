package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/survey"
)

func (s *server) myCourses(w http.ResponseWriter, r *http.Request, u store.User) error {
	rows, err := s.q.MyCourses(r.Context(), u.ID)
	if err != nil {
		return err
	}
	paths, err := s.q.MyPaths(r.Context(), u.ID)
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
		// Certificate is the code of the learner's certificate, or empty.
		Certificate string `json:"certificate"`
		// RenewBefore is set when the course was assigned again because an earlier certificate
		// expires at that time.
		RenewBefore *time.Time `json:"renew_before"`
		// HandedIn is true while work of the learner waits for a grade.
		HandedIn bool `json:"handed_in"`
		// WaitsFor are the courses to complete before this one opens.
		WaitsFor []enroll.Course `json:"waits_for"`
	}
	out := struct {
		Courses []item   `json:"courses"`
		Paths   []myPath `json:"paths"`
	}{[]item{}, myPaths(paths)}
	waiting := enroll.Waiting(rows, paths)
	for _, c := range rows {
		out.Courses = append(out.Courses, item{c.ID, c.Title, c.Description, c.LessonCount, c.LessonsDone, c.DueAt, c.CompletedAt,
			c.Category, c.Certificate, c.RenewBefore, c.HandedIn, append([]enroll.Course{}, waiting[c.ID]...)})
	}
	return reply(w, http.StatusOK, out)
}

type myLesson struct {
	ID           int64  `json:"id"`
	ChapterTitle string `json:"chapter_title"`
	Title        string `json:"title"`
	Kind         string `json:"kind"`
	// ContentType is the one of the file, if the lesson has a file.
	ContentType string `json:"content_type"`
	Done        bool   `json:"done"`
	// Locked lessons open once every lesson before them is done.
	Locked bool `json:"locked"`
}

// outline is a course as one learner sees it.
type outline struct {
	store.MyCourseRow
	// waitsFor are the courses to complete before this one opens.
	waitsFor []enroll.Course
	lessons  []myLesson
}

func readOutline(ctx context.Context, q *store.Queries, user, course int64) (o outline, err error) {
	if o.MyCourseRow, err = q.MyCourse(ctx, store.MyCourseParams{UserID: user, CourseID: course}); err != nil {
		return o, err
	}
	if o.CompletedAt == nil && o.LessonsDone == 0 && o.LastLessonID == nil {
		if o.waitsFor, err = enroll.First(ctx, q, user, course); err != nil {
			return o, err
		}
	}
	rows, err := q.MyLessons(ctx, store.MyLessonsParams{UserID: user, CourseID: course})
	if err != nil {
		return o, err
	}
	o.lessons = []myLesson{}
	locked := len(o.waitsFor) > 0
	for _, l := range rows {
		// What someone has completed stays open, even when new lessons were added before it.
		o.lessons = append(o.lessons, myLesson{l.ID, l.ChapterTitle, l.Title, l.Kind, l.ContentType, l.Done, locked && !l.Done})
		if o.Ordered && !l.Done {
			locked = true
		}
	}
	return o, nil
}

func (s *server) myCourse(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	o, err := readOutline(r.Context(), s.q, u.ID, id)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, struct {
		ID           int64           `json:"id"`
		Title        string          `json:"title"`
		Description  string          `json:"description"`
		LastLessonID *int64          `json:"last_lesson_id"`
		DueAt        *time.Time      `json:"due_at"`
		CompletedAt  *time.Time      `json:"completed_at"`
		Certificate  string          `json:"certificate"`
		RenewBefore  *time.Time      `json:"renew_before"`
		HandedIn     bool            `json:"handed_in"`
		WaitsFor     []enroll.Course `json:"waits_for"`
		Lessons      []myLesson      `json:"lessons"`
	}{o.ID, o.Title, o.Description, o.LastLessonID, o.DueAt, o.CompletedAt, o.Certificate, o.RenewBefore, o.HandedIn,
		append([]enroll.Course{}, o.waitsFor...), o.lessons})
}

// openLesson checks that the learner has the course and has reached the lesson.
func openLesson(r *http.Request, q *store.Queries, user int64) (course int64, lesson myLesson, err error) {
	if course, err = pathID(r, "id"); err != nil {
		return
	}
	id, err := pathID(r, "lesson")
	if err != nil {
		return
	}
	lesson, err = reachedLesson(r.Context(), q, user, course, id)
	return
}

func reachedLesson(ctx context.Context, q *store.Queries, user, course, id int64) (lesson myLesson, err error) {
	o, err := readOutline(ctx, q, user, course)
	if err != nil {
		return
	}
	for _, l := range o.lessons {
		if l.ID == id {
			switch {
			case l.Locked && len(o.waitsFor) > 0:
				err = errCourseLocked
			case l.Locked:
				err = errLocked
			}
			return l, err
		}
	}
	return lesson, errNotFound
}

func (s *server) myLesson(w http.ResponseWriter, r *http.Request, u store.User) error {
	course, lesson, err := openLesson(r, s.q, u.ID)
	if err != nil {
		return err
	}
	l, err := s.q.PublishedLesson(r.Context(), store.PublishedLessonParams{CourseID: course, LessonID: lesson.ID})
	if err != nil {
		return err
	}
	// Remembered so that the learner can continue here next time.
	if err := s.q.SetLastLesson(r.Context(), store.SetLastLessonParams{UserID: u.ID, CourseID: course, LessonID: &lesson.ID}); err != nil {
		return err
	}
	out := struct {
		ID         int64            `json:"id"`
		Title      string           `json:"title"`
		Kind       string           `json:"kind"`
		Body       string           `json:"body"`
		URL        string           `json:"url"`
		PlayerURL  string           `json:"player_url,omitempty"`
		File       *fileInfo        `json:"file"`
		MustPlay   bool             `json:"must_play"`
		Quiz       *myQuiz          `json:"quiz"`
		Survey     *survey.Settings `json:"survey"`
		Assignment *myTask          `json:"assignment"`
		recording
	}{ID: l.LessonID, Title: l.Title, Kind: l.Kind, Body: l.Body, URL: l.Url, MustPlay: l.MustPlay}
	if out.PlayerURL, err = s.playerURL(r.Context(), u, l.Kind, l.Url); err != nil {
		return err
	}
	switch l.Kind {
	case "file":
		if l.Settings != nil {
			if err := json.Unmarshal(l.Settings, &out.recording); err != nil {
				return err
			}
		}
	case "quiz":
		if out.Quiz, err = s.quizState(r.Context(), u.ID, course, l); err != nil {
			return err
		}
	case "survey":
		if err := json.Unmarshal(l.Settings, &out.Survey); err != nil {
			return err
		}
	case "assignment":
		if out.Assignment, err = s.taskState(r.Context(), u.ID, course, l); err != nil {
			return err
		}
	}
	if l.FileID != nil {
		info := s.fileInfo(store.File{ID: *l.FileID, Name: l.FileName, ContentType: l.ContentType, View: l.View})
		out.File = &info
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) completeLesson(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	err = s.change(r, func(q *store.Queries, c *enroll.Changes) error {
		if _, err := q.LockEnrollment(r.Context(), store.LockEnrollmentParams{UserID: u.ID, CourseID: id}); err != nil {
			return err
		}
		course, lesson, err := openLesson(r, q, u.ID)
		if err != nil {
			return err
		}
		switch lesson.Kind {
		case "quiz":
			// Only passing the quiz completes it.
			return errQuizNotPassed
		case "survey", "assignment", "scorm", "cmi5":
			// Only answering or passing it completes it.
			return errInvalid
		}
		return c.CompleteLesson(r.Context(), u.ID, course, lesson.ID)
	})
	if err != nil {
		return err
	}
	return s.myCourse(w, r, u)
}
