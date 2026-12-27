package httpapi

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/jobs"
)

const (
	maxWorkText = 50_000
	maxFeedback = 10_000
	maxFiles    = 10
	// maxUnused is how many files someone can upload without handing them in. The worker deletes
	// those after a day.
	maxUnused = 50
)

// task is what the author of a course decides about a lesson of the kind "assignment". That word
// already means giving people a course here.
type task struct {
	// Text and Files say what learners can hand in.
	Text      bool `json:"text"`
	Files     bool `json:"files"`
	PassScore int  `json:"pass_score"`
}

func (t task) valid() bool {
	return (t.Text || t.Files) && t.PassScore >= 0 && t.PassScore <= 100
}

func readTask(settings []byte) (task, error) {
	// What a new one starts with.
	t := task{Text: true, Files: true, PassScore: 50}
	if settings == nil {
		return t, nil
	}
	err := json.Unmarshal(settings, &t)
	return t, err
}

type workFile struct {
	fileInfo
	Size int64 `json:"size"`
}

// work is what a learner has handed in, with its grade.
type work struct {
	ID          int64      `json:"id"`
	SubmittedAt time.Time  `json:"submitted_at"`
	Text        string     `json:"text"`
	Files       []workFile `json:"files"`
	// GradedAt and Score are null while the work waits for a grade.
	GradedAt *time.Time `json:"graded_at"`
	GradedBy string     `json:"graded_by"`
	Score    *int32     `json:"score"`
	Passed   bool       `json:"passed"`
	Feedback string     `json:"feedback"`
	// Archived work was handed in before the course was assigned again.
	Archived bool `json:"archived"`
}

// learnerWork returns everything that a learner has handed in for a lesson, newest first.
func (s *server) learnerWork(ctx context.Context, p store.LearnerSubmissionsParams) ([]work, error) {
	rows, err := s.q.LearnerSubmissions(ctx, p)
	if err != nil {
		return nil, err
	}
	out := []work{}
	index := map[int64]int{}
	var ids []int64
	for i, w := range rows {
		out = append(out, work{w.ID, w.SubmittedAt, w.Body, []workFile{}, w.GradedAt, w.GradedBy, w.Score, w.Passed, w.Feedback, w.Archived})
		index[w.ID] = i
		ids = append(ids, w.ID)
	}
	if len(ids) == 0 {
		return out, nil
	}
	files, err := s.q.SubmissionFiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		w := &out[index[*f.SubmissionID]]
		w.Files = append(w.Files, workFile{s.fileInfo(f), f.Size})
	}
	return out, nil
}

// myTask is an assignment as a learner sees it.
type myTask struct {
	task
	Work []work `json:"work"`
}

func (s *server) taskState(ctx context.Context, user, course int64, l store.PublishedLessonRow) (*myTask, error) {
	t, err := readTask(l.Settings)
	if err != nil {
		return nil, err
	}
	all, err := s.learnerWork(ctx, store.LearnerSubmissionsParams{UserID: user, CourseID: course, LessonID: l.LessonID})
	if err != nil {
		return nil, err
	}
	out := &myTask{t, []work{}}
	for _, w := range all {
		// Someone who takes the course again starts from zero.
		if !w.Archived {
			out.Work = append(out.Work, w)
		}
	}
	return out, nil
}

// openTask returns an assignment that the learner can hand in.
func openTask(r *http.Request, q *store.Queries, user int64) (course, lesson int64, t task, err error) {
	course, l, err := openLesson(r, q, user)
	if err != nil {
		return 0, 0, t, err
	}
	if l.Kind != "assignment" {
		return 0, 0, t, errNotFound
	}
	if l.Done {
		return 0, 0, t, errWorkChanged
	}
	p, err := q.PublishedLesson(r.Context(), store.PublishedLessonParams{CourseID: course, LessonID: l.ID})
	if err != nil {
		return 0, 0, t, err
	}
	t, err = readTask(p.Settings)
	return course, l.ID, t, err
}

// createWorkFile announces the upload of a file that a learner is going to hand in.
func (s *server) createWorkFile(w http.ResponseWriter, r *http.Request, u store.User) error {
	course, _, t, err := openTask(r, s.q, u.ID)
	if err != nil {
		return err
	}
	if !t.Files {
		return errWorkChanged
	}
	n, err := s.q.CountUnusedFiles(r.Context(), u.ID)
	if err != nil {
		return err
	}
	if n >= maxUnused {
		return errRateLimited
	}
	return s.announceFile(w, r, u, &course)
}

// handIn stores the work of a learner for an assignment. It replaces what has not been graded.
func (s *server) handIn(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	in, err := decode[struct {
		Text    string
		FileIDs []uuid.UUID `json:"file_ids"`
	}](r)
	if err != nil {
		return err
	}
	text, files := strings.TrimSpace(in.Text), append([]uuid.UUID{}, in.FileIDs...)
	if text == "" && len(files) == 0 || utf8.RuneCountInString(text) > maxWorkText || strings.Contains(text, "\x00") || len(files) > maxFiles {
		return errInvalid
	}
	ctx := r.Context()
	err = s.tx(r, func(q *store.Queries, tx pgx.Tx) error {
		// Grading takes the same lock.
		if _, err := q.LockEnrollment(ctx, store.LockEnrollmentParams{UserID: u.ID, CourseID: id}); err != nil {
			return err
		}
		course, lesson, t, err := openTask(r, q, u.ID)
		if err != nil {
			return err
		}
		if text != "" && !t.Text || len(files) > 0 && !t.Files {
			return errWorkChanged
		}
		work, err := q.HandIn(ctx, store.HandInParams{UserID: u.ID, CourseID: course, LessonID: lesson, Body: text})
		if err != nil {
			return err
		}
		if err := q.RemoveFiles(ctx, store.RemoveFilesParams{SubmissionID: work, Keep: files}); err != nil {
			return err
		}
		handedIn, err := q.HandInFiles(ctx, store.HandInFilesParams{SubmissionID: work, Ids: files, UserID: u.ID, CourseID: course})
		if err != nil {
			return err
		}
		if len(handedIn) != len(files) {
			// For example because it was uploaded days ago.
			return errUploadFailed
		}
		return jobs.AddViews(ctx, tx, s.jobs, s.cfg, handedIn...)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

const workPerPage = 50

func (s *server) listSubmissions(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	type item struct {
		ID          int64     `json:"id"`
		Lesson      string    `json:"lesson"`
		Name        string    `json:"name"`
		Email       string    `json:"email"`
		SubmittedAt time.Time `json:"submitted_at"`
		// Score is null while the work waits for a grade.
		Score  *int32 `json:"score"`
		Passed bool   `json:"passed"`
	}
	out := struct {
		Submissions []item `json:"submissions"`
		Next        *int64 `json:"next"`
	}{Submissions: []item{}}
	if r.URL.Query().Get("graded") == "true" {
		before, err := queryID(r, "from", math.MaxInt64)
		if err != nil {
			return err
		}
		rows, err := s.q.GradedSubmissions(r.Context(), store.GradedSubmissionsParams{CourseID: c.ID, BeforeID: before, Query: search(r), MaxRows: workPerPage + 1})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out.Submissions = append(out.Submissions, item{x.ID, x.Lesson, x.Name, x.Email, x.SubmittedAt, x.Score, x.Passed})
		}
	} else {
		after, err := queryID(r, "from", 0)
		if err != nil {
			return err
		}
		rows, err := s.q.WaitingSubmissions(r.Context(), store.WaitingSubmissionsParams{CourseID: c.ID, AfterID: after, Query: search(r), MaxRows: workPerPage + 1})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out.Submissions = append(out.Submissions, item{x.ID, x.Lesson, x.Name, x.Email, x.SubmittedAt, nil, false})
		}
	}
	if len(out.Submissions) > workPerPage {
		out.Submissions = out.Submissions[:workPerPage]
		out.Next = &out.Submissions[workPerPage-1].ID
	}
	return reply(w, http.StatusOK, out)
}

func (s *server) getSubmission(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	id, err := pathID(r, "submission")
	if err != nil {
		return err
	}
	x, err := s.q.Submission(r.Context(), store.SubmissionParams{ID: id, CourseID: c.ID})
	if err != nil {
		return err
	}
	t, err := readTask(x.Settings)
	if err != nil {
		return err
	}
	all, err := s.learnerWork(r.Context(), store.LearnerSubmissionsParams{UserID: x.UserID, CourseID: c.ID, LessonID: x.LessonID})
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, struct {
		Lesson       string `json:"lesson"`
		Instructions string `json:"instructions"`
		PassScore    int    `json:"pass_score"`
		Learner      person `json:"learner"`
		Work         []work `json:"work"`
	}{x.Title, x.Body, t.PassScore, person{x.UserID, x.Name, x.Email}, all})
}

// grade gives work a score. When that is enough, the learner has completed the lesson.
func (s *server) grade(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	id, err := pathID(r, "submission")
	if err != nil {
		return err
	}
	in, err := decode[struct {
		// SubmittedAt tells which version has been graded, because learners can replace their work.
		SubmittedAt time.Time `json:"submitted_at"`
		Score       *int32
		Feedback    string
	}](r)
	if err != nil {
		return err
	}
	feedback := strings.TrimSpace(in.Feedback)
	if in.Score == nil || *in.Score < 0 || *in.Score > 100 || utf8.RuneCountInString(feedback) > maxFeedback || strings.Contains(feedback, "\x00") {
		return errInvalid
	}
	ctx := r.Context()
	err = s.change(r, func(q *store.Queries, changes *enroll.Changes) error {
		x, err := q.Submission(ctx, store.SubmissionParams{ID: id, CourseID: c.ID})
		if err != nil {
			return err
		}
		if _, err := q.LockEnrollment(ctx, store.LockEnrollmentParams{UserID: x.UserID, CourseID: c.ID}); err != nil {
			return err
		}
		t, err := readTask(x.Settings)
		if err != nil {
			return err
		}
		passed := int(*in.Score) >= t.PassScore
		n, err := q.Grade(ctx, store.GradeParams{ID: id, SubmittedAt: in.SubmittedAt, Score: *in.Score, Passed: passed, Feedback: feedback, GradedBy: u.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return errWorkChanged
		}
		if passed {
			if err := changes.CompleteLesson(ctx, x.UserID, c.ID, x.LessonID); err != nil {
				return err
			}
		}
		if err := logEvent(ctx, q, u, "assignment.graded", x.Title, details{"person": x.Name, "score": *in.Score}); err != nil {
			return err
		}
		return changes.Queue(ctx, []river.InsertManyParams{{Args: jobs.GradedEmailArgs{SubmissionID: id}}})
	})
	if err != nil {
		return err
	}
	next, err := s.q.WaitingSubmissions(ctx, store.WaitingSubmissionsParams{CourseID: c.ID, MaxRows: 1})
	if err != nil {
		return err
	}
	// The next work to grade, or null.
	out := map[string]*int64{"next": nil}
	if len(next) > 0 {
		out["next"] = &next[0].ID
	}
	return reply(w, http.StatusOK, out)
}

// waiting counts the work to grade by course.
func (s *server) waiting(ctx context.Context, courses ...int64) (map[int64]int32, error) {
	rows, err := s.q.CountWaiting(ctx, courses)
	out := map[int64]int32{}
	for _, row := range rows {
		out[row.CourseID] = row.Waiting
	}
	return out, err
}
