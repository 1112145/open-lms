package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/enroll"
	"github.com/1112145/open-lms/internal/quiz"
)

type question struct {
	ID int64 `json:"id"`
	quiz.Question
}

func courseQuestions(ctx context.Context, q *store.Queries, course int64) ([]question, error) {
	rows, err := q.ListQuestions(ctx, course)
	if err != nil {
		return nil, err
	}
	out := []question{}
	for _, row := range rows {
		item := question{ID: row.ID}
		if err := json.Unmarshal(row.Content, &item.Question); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *server) listQuestions(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	list, err := courseQuestions(r.Context(), s.q, c.ID)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string][]question{"questions": list})
}

// decodeQuestion returns the checked question in the form that is stored.
func decodeQuestion(r *http.Request) ([]byte, error) {
	in, err := decode[quiz.Question](r)
	if err != nil {
		return nil, err
	}
	if in, err = in.Clean(); err != nil {
		return nil, apiError{http.StatusBadRequest, err.Error()}
	}
	return json.Marshal(in)
}

func (s *server) createQuestion(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	content, err := decodeQuestion(r)
	if err != nil {
		return err
	}
	var id int64
	// The draft itself changes only when a quiz starts to use the question.
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if _, err := q.LockCourse(r.Context(), c.ID); err != nil {
			return err
		}
		existing, err := q.ListQuestions(r.Context(), c.ID)
		if err != nil {
			return err
		}
		if len(existing) >= quiz.MaxQuestions {
			return errManyQuestions
		}
		id, err = q.CreateQuestion(r.Context(), store.CreateQuestionParams{CourseID: c.ID, Content: content})
		return err
	})
	if err != nil {
		return err
	}
	return reply(w, http.StatusCreated, map[string]int64{"id": id})
}

func (s *server) updateQuestion(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	id, err := pathID(r, "question")
	if err != nil {
		return err
	}
	content, err := decodeQuestion(r)
	if err != nil {
		return err
	}
	err = s.changeCourse(r, c.ID, func(q *store.Queries) error {
		n, err := q.UpdateQuestion(r.Context(), store.UpdateQuestionParams{ID: id, CourseID: c.ID, Content: content})
		if err == nil && n == 0 {
			err = errNotFound
		}
		return err
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) deleteQuestion(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	id, err := pathID(r, "question")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		if _, err := q.LockCourse(r.Context(), c.ID); err != nil {
			return err
		}
		quizzes, err := draftQuizzes(r.Context(), q, c.ID)
		if err != nil {
			return err
		}
		for _, settings := range quizzes {
			if slices.Contains(settings.QuestionIDs, id) {
				return errQuestionInUse
			}
		}
		n, err := q.DeleteQuestion(r.Context(), store.DeleteQuestionParams{ID: id, CourseID: c.ID})
		if err == nil && n == 0 {
			err = errNotFound
		}
		return err
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// draftQuizzes returns the settings of each quiz by lesson.
func draftQuizzes(ctx context.Context, q *store.Queries, course int64) (map[int64]quiz.Settings, error) {
	rows, err := q.DraftQuizzes(ctx, course)
	if err != nil {
		return nil, err
	}
	out := map[int64]quiz.Settings{}
	for _, row := range rows {
		var settings quiz.Settings
		if row.Settings != nil {
			if err := json.Unmarshal(row.Settings, &settings); err != nil {
				return nil, err
			}
		}
		out[row.ID] = settings
	}
	return out, nil
}

// saveQuiz must run while the course is locked, so that no question disappears meanwhile.
func saveQuiz(ctx context.Context, q *store.Queries, course, lesson int64, settings quiz.Settings) error {
	questions, err := courseQuestions(ctx, q, course)
	if err != nil {
		return err
	}
	known := map[int64]bool{}
	for _, item := range questions {
		known[item.ID] = true
	}
	for _, id := range settings.QuestionIDs {
		if !known[id] {
			return errInvalid
		}
	}
	if settings.QuestionIDs == nil {
		settings.QuestionIDs = []int64{}
	}
	b, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	return q.SetLessonSettings(ctx, store.SetLessonSettingsParams{ID: lesson, CourseID: course, Settings: b})
}

// publishQuizzes copies the questions into the published lessons.
func publishQuizzes(ctx context.Context, q *store.Queries, course int64) error {
	quizzes, err := draftQuizzes(ctx, q, course)
	if err != nil || len(quizzes) == 0 {
		return err
	}
	questions, err := courseQuestions(ctx, q, course)
	if err != nil {
		return err
	}
	byID := map[int64]quiz.Question{}
	for _, item := range questions {
		byID[item.ID] = item.Question
	}
	for lesson, settings := range quizzes {
		p := quiz.Published{Settings: settings}
		for _, id := range settings.QuestionIDs {
			p.Questions = append(p.Questions, byID[id])
		}
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if err := q.PublishQuiz(ctx, store.PublishQuizParams{CourseID: course, LessonID: lesson, Settings: b}); err != nil {
			return err
		}
	}
	return nil
}

type attemptItem struct {
	ID          int64      `json:"id"`
	StartedAt   time.Time  `json:"started_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	Score       *int32     `json:"score"`
	Passed      bool       `json:"passed"`
}

// myQuiz is what a learner knows about a quiz before starting it.
type myQuiz struct {
	Questions   int `json:"questions"`
	TimeLimit   int `json:"time_limit"`
	PassScore   int `json:"pass_score"`
	MaxAttempts int `json:"max_attempts"`
	// Used counts the attempts that count to the limit.
	Used     int           `json:"used"`
	Attempts []attemptItem `json:"attempts"`
}

func expired(deadline *time.Time, grace time.Duration) bool {
	return deadline != nil && time.Now().After(deadline.Add(grace))
}

func (s *server) quizState(ctx context.Context, user, course int64, l store.PublishedLessonRow) (*myQuiz, error) {
	var p quiz.Published
	if err := json.Unmarshal(l.Settings, &p); err != nil {
		return nil, err
	}
	params := store.MyAttemptsParams{UserID: user, CourseID: course, LessonID: l.LessonID}
	rows, err := s.q.MyAttempts(ctx, params)
	if err != nil {
		return nil, err
	}
	for _, a := range rows {
		if a.SubmittedAt == nil && expired(a.Deadline, 0) {
			// The time ran out while the page was closed.
			if err := s.finish(ctx, store.QuizAttempt{ID: a.ID, UserID: user, CourseID: course}, nil); err != nil {
				return nil, err
			}
			if rows, err = s.q.MyAttempts(ctx, params); err != nil {
				return nil, err
			}
			break
		}
	}
	out := &myQuiz{p.Count(), p.TimeLimit, p.PassScore, p.MaxAttempts, 0, []attemptItem{}}
	for _, a := range rows {
		out.Attempts = append(out.Attempts, attemptItem{a.ID, a.StartedAt, a.SubmittedAt, a.Score, a.Passed})
		if !a.Forgiven {
			out.Used++
		}
	}
	return out, nil
}

func (s *server) finish(ctx context.Context, a store.QuizAttempt, answers []quiz.Answer) error {
	return enroll.Run(ctx, s.pool, s.jobs, s.cfg.Location, func(c *enroll.Changes) error {
		c.TrackCompletions = s.cfg.XAPIURL != ""
		return c.FinishQuiz(ctx, a, answers)
	})
}

type attemptView struct {
	attemptItem
	CourseID int64 `json:"course_id"`
	LessonID int64 `json:"lesson_id"`
	// SecondsLeft avoids comparing the clocks of the server and the browser.
	SecondsLeft *int          `json:"seconds_left"`
	Questions   []quiz.View   `json:"questions"`
	Answers     []quiz.Answer `json:"answers"`
	// Review is only there after submitting, if the instructor allows it.
	Review []quiz.Review `json:"review"`
}

func replyAttempt(w http.ResponseWriter, status int, a store.QuizAttempt) error {
	var paper quiz.Paper
	out := attemptView{attemptItem: attemptItem{a.ID, a.StartedAt, a.SubmittedAt, a.Score, a.Passed}, CourseID: a.CourseID, LessonID: a.LessonID}
	if err := errors.Join(json.Unmarshal(a.Paper, &paper), json.Unmarshal(a.Answers, &out.Answers)); err != nil {
		return err
	}
	if a.SubmittedAt == nil && a.Deadline != nil {
		left := max(0, int(time.Until(*a.Deadline).Seconds()))
		out.SecondsLeft = &left
	}
	out.Questions = paper.View()
	if a.SubmittedAt != nil && paper.ShowAnswers {
		out.Review = paper.Review(out.Answers)
	}
	return reply(w, status, out)
}

// startAttempt continues the open attempt if there is one.
func (s *server) startAttempt(w http.ResponseWriter, r *http.Request, u store.User) error {
	course, lesson, err := openLesson(r, s.q, u.ID)
	if err != nil {
		return err
	}
	if lesson.Kind != "quiz" {
		return errNotFound
	}
	l, err := s.q.PublishedLesson(r.Context(), store.PublishedLessonParams{CourseID: course, LessonID: lesson.ID})
	if err != nil {
		return err
	}
	// Closes an attempt whose time is over.
	if _, err := s.quizState(r.Context(), u.ID, course, l); err != nil {
		return err
	}
	var a store.QuizAttempt
	status := http.StatusCreated
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		// Two clicks must not start two attempts.
		if _, err := q.LockEnrollment(r.Context(), store.LockEnrollmentParams{UserID: u.ID, CourseID: course}); err != nil {
			return err
		}
		if l, err = q.PublishedLesson(r.Context(), store.PublishedLessonParams{CourseID: course, LessonID: lesson.ID}); err != nil {
			return err
		}
		var p quiz.Published
		if err := json.Unmarshal(l.Settings, &p); err != nil {
			return err
		}
		rows, err := q.MyAttempts(r.Context(), store.MyAttemptsParams{UserID: u.ID, CourseID: course, LessonID: lesson.ID})
		if err != nil {
			return err
		}
		used := 0
		for _, row := range rows {
			if row.SubmittedAt == nil {
				status = http.StatusOK
				a, err = q.Attempt(r.Context(), store.AttemptParams{ID: row.ID, UserID: u.ID})
				return err
			}
			if !row.Forgiven {
				used++
			}
		}
		if p.MaxAttempts > 0 && used >= p.MaxAttempts {
			return errNoAttemptsLeft
		}
		paper, err := json.Marshal(p.NewPaper())
		if err != nil {
			return err
		}
		params := store.CreateAttemptParams{UserID: u.ID, CourseID: course, LessonID: lesson.ID, Paper: paper}
		if p.TimeLimit > 0 {
			deadline := time.Now().Add(time.Duration(p.TimeLimit) * time.Minute)
			params.Deadline = &deadline
		}
		a, err = q.CreateAttempt(r.Context(), params)
		return err
	})
	if err != nil {
		return err
	}
	return replyAttempt(w, status, a)
}

func (s *server) attempt(r *http.Request, u store.User) (store.QuizAttempt, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return store.QuizAttempt{}, err
	}
	return s.q.Attempt(r.Context(), store.AttemptParams{ID: id, UserID: u.ID})
}

func (s *server) getAttempt(w http.ResponseWriter, r *http.Request, u store.User) error {
	a, err := s.attempt(r, u)
	if err != nil {
		return err
	}
	if a.SubmittedAt == nil && expired(a.Deadline, 0) {
		if err := s.finish(r.Context(), a, nil); err != nil {
			return err
		}
		if a, err = s.attempt(r, u); err != nil {
			return err
		}
	}
	return replyAttempt(w, http.StatusOK, a)
}

func decodeAnswers(r *http.Request, a store.QuizAttempt) ([]quiz.Answer, error) {
	in, err := decode[struct{ Answers []quiz.Answer }](r)
	if err != nil {
		return nil, err
	}
	var paper quiz.Paper
	if err := json.Unmarshal(a.Paper, &paper); err != nil {
		return nil, err
	}
	if in.Answers == nil || !paper.ValidAnswers(in.Answers) {
		return nil, errInvalid
	}
	return in.Answers, nil
}

func (s *server) saveAttempt(w http.ResponseWriter, r *http.Request, u store.User) error {
	a, err := s.attempt(r, u)
	if err != nil {
		return err
	}
	answers, err := decodeAnswers(r, a)
	if err != nil {
		return err
	}
	b, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	n, err := s.q.SaveAnswers(r.Context(), store.SaveAnswersParams{ID: a.ID, UserID: u.ID, Answers: b})
	if err != nil {
		return err
	}
	if n == 0 {
		return errAttemptOver
	}
	return noContent(w)
}

func (s *server) submitAttempt(w http.ResponseWriter, r *http.Request, u store.User) error {
	a, err := s.attempt(r, u)
	if err != nil {
		return err
	}
	answers, err := decodeAnswers(r, a)
	if err != nil {
		return err
	}
	// The browser submits when the time is up, so allow for a slow connection. Later than
	// that, only what was saved in time counts.
	if expired(a.Deadline, 10*time.Second) {
		answers = nil
	}
	if err := s.finish(r.Context(), a, answers); err != nil {
		return err
	}
	if a, err = s.attempt(r, u); err != nil {
		return err
	}
	return replyAttempt(w, http.StatusOK, a)
}

func (s *server) learnerAttempts(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	user, err := pathID(r, "user")
	if err != nil {
		return err
	}
	rows, err := s.q.LearnerAttempts(r.Context(), store.LearnerAttemptsParams{UserID: user, CourseID: c.ID})
	if err != nil {
		return err
	}
	type item struct {
		attemptItem
		Title    string `json:"title"`
		Forgiven bool   `json:"forgiven"`
	}
	out := []item{}
	for _, a := range rows {
		out = append(out, item{attemptItem{a.ID, a.StartedAt, a.SubmittedAt, a.Score, a.Passed}, a.Title, a.Forgiven})
	}
	return reply(w, http.StatusOK, map[string][]item{"attempts": out})
}

func (s *server) forgiveAttempts(w http.ResponseWriter, r *http.Request, u store.User) error {
	c, err := s.editable(r, u)
	if err != nil {
		return err
	}
	user, err := pathID(r, "user")
	if err != nil {
		return err
	}
	err = s.tx(r, func(q *store.Queries, _ pgx.Tx) error {
		n, err := q.ForgiveAttempts(r.Context(), store.ForgiveAttemptsParams{UserID: user, CourseID: c.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		return s.logPerson(r.Context(), q, u, "quiz.attempts_forgiven", c.Title, user)
	})
	if err != nil {
		return err
	}
	return noContent(w)
}
