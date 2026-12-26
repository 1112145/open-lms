package quiz

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-lms/internal/db/store"
)

// Finish grades an attempt and, when it is passed, completes the lesson. It must run in a
// transaction. Answers that arrive with the last request replace the saved ones, unless they
// are nil. Finishing twice changes nothing.
func Finish(ctx context.Context, q *store.Queries, attempt store.QuizAttempt, answers []Answer) error {
	// The enrollment is locked first, in the same order as when a course is published. There is
	// none when the course has been taken away, and then only the attempt is graded.
	_, err := q.LockEnrollment(ctx, store.LockEnrollmentParams{UserID: attempt.UserID, CourseID: attempt.CourseID})
	enrolled := err == nil
	if err != nil && !isNoRows(err) {
		return err
	}
	a, err := q.LockAttempt(ctx, attempt.ID)
	if err != nil || a.SubmittedAt != nil {
		return err
	}
	var paper Paper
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
	if err := q.FinishAttempt(ctx, store.FinishAttemptParams{ID: a.ID, Answers: saved, Score: &score32, Passed: passed}); err != nil {
		return err
	}
	if !passed || !enrolled {
		return nil
	}
	return CompleteLesson(ctx, q, a.UserID, a.CourseID, a.LessonID)
}

// CompleteLesson records a completed lesson once. The enrollment must be locked.
func CompleteLesson(ctx context.Context, q *store.Queries, user, course, lesson int64) error {
	// A lesson can disappear from the published course while someone is taking it.
	if _, err := q.PublishedLesson(ctx, store.PublishedLessonParams{CourseID: course, LessonID: lesson}); isNoRows(err) {
		return nil
	} else if err != nil {
		return err
	}
	n, err := q.CompleteLesson(ctx, store.CompleteLessonParams{UserID: user, CourseID: course, LessonID: lesson})
	if err != nil || n == 0 {
		return err
	}
	completed, err := q.CountLesson(ctx, store.CountLessonParams{UserID: user, CourseID: course})
	if err != nil || !completed {
		return err
	}
	return q.LogCompletion(ctx, store.LogCompletionParams{UserID: user, CourseID: course})
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
