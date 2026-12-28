package enroll

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/1112145/open-lms/internal/db/store"
	"github.com/1112145/open-lms/internal/quiz"
)

// Statement uses one id and timestamp for all delivery attempts.
type Statement struct {
	ID           uuid.UUID
	At           time.Time
	User, Course int64
}

func (Statement) Kind() string { return "xapi_completion" }

// FinishQuiz grades an attempt and, when it is passed, completes the lesson. Answers that arrive
// with the last request replace the saved ones, unless they are nil. Finishing twice changes
// nothing.
func (c *Changes) FinishQuiz(ctx context.Context, attempt store.QuizAttempt, answers []quiz.Answer) error {
	// The enrollment is locked first, in the same order as when a course is published. There is
	// none when the course has been taken away, and then only the attempt is graded.
	_, err := c.Q.LockEnrollment(ctx, store.LockEnrollmentParams{UserID: attempt.UserID, CourseID: attempt.CourseID})
	enrolled := err == nil
	if err != nil && !isNoRows(err) {
		return err
	}
	a, err := c.Q.LockAttempt(ctx, attempt.ID)
	if err != nil || a.SubmittedAt != nil {
		return err
	}
	var paper quiz.Paper
	if err := json.Unmarshal(a.Paper, &paper); err != nil {
		return err
	}
	if answers == nil {
		if err := json.Unmarshal(a.Answers, &answers); err != nil {
			return err
		}
	}
	saved, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	score, passed := paper.Grade(answers)
	score32 := int32(score)
	if err := c.Q.FinishAttempt(ctx, store.FinishAttemptParams{ID: a.ID, Answers: saved, Score: &score32, Passed: passed}); err != nil {
		return err
	}
	if !passed || !enrolled {
		return nil
	}
	return c.CompleteLesson(ctx, a.UserID, a.CourseID, a.LessonID)
}

// CompleteLesson records a completed lesson once. The enrollment must be locked.
func (c *Changes) CompleteLesson(ctx context.Context, user, course, lesson int64) error {
	// A lesson can disappear from the published course while someone is taking it.
	if _, err := c.Q.PublishedLesson(ctx, store.PublishedLessonParams{CourseID: course, LessonID: lesson}); isNoRows(err) {
		return nil
	} else if err != nil {
		return err
	}
	n, err := c.Q.CompleteLesson(ctx, store.CompleteLessonParams{UserID: user, CourseID: course, LessonID: lesson})
	if err != nil || n == 0 {
		return err
	}
	completed, err := c.Q.CountLesson(ctx, store.CountLessonParams{UserID: user, CourseID: course})
	if err != nil || !completed {
		return err
	}
	c.Completed(course, []int64{user})
	if c.TrackCompletions {
		if _, err := c.jobs.InsertTx(ctx, c.tx, Statement{uuid.New(), time.Now().UTC(), user, course}, nil); err != nil {
			return err
		}
	}
	return c.Q.LogCompletion(ctx, store.LogCompletionParams{UserID: user, CourseID: course})
}
