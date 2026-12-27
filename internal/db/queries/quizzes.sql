-- name: ListQuestions :many
SELECT * FROM questions WHERE course_id = @course_id ORDER BY id;

-- name: CreateQuestion :one
INSERT INTO questions (course_id, content) VALUES (@course_id, @content) RETURNING id;

-- name: CreateQuestions :many
-- The ids come in the order of the contents.
INSERT INTO questions (course_id, content)
SELECT @course_id, c.content FROM unnest(@contents::jsonb[]) WITH ORDINALITY AS c (content, position) ORDER BY c.position
RETURNING id;

-- name: UpdateQuestion :execrows
UPDATE questions SET content = @content WHERE id = @id AND course_id = @course_id;

-- name: DeleteQuestion :execrows
DELETE FROM questions WHERE id = @id AND course_id = @course_id;

-- name: DraftQuizzes :many
SELECT id, title, settings FROM lessons WHERE course_id = @course_id AND kind = 'quiz';

-- name: PublishQuiz :exec
UPDATE published_lessons SET settings = @settings WHERE course_id = @course_id AND lesson_id = @lesson_id;

-- name: MyAttempts :many
SELECT id, started_at, deadline, submitted_at, score, passed, forgiven FROM quiz_attempts
WHERE user_id = @user_id AND course_id = @course_id AND lesson_id = @lesson_id AND NOT archived ORDER BY id;

-- name: CreateAttempt :one
INSERT INTO quiz_attempts (user_id, course_id, lesson_id, deadline, paper)
VALUES (@user_id, @course_id, @lesson_id, sqlc.narg('deadline'), @paper) RETURNING *;

-- name: Attempt :one
SELECT * FROM quiz_attempts WHERE id = @id AND user_id = @user_id;

-- name: LockAttempt :one
SELECT * FROM quiz_attempts WHERE id = @id FOR UPDATE;

-- name: SaveAnswers :execrows
UPDATE quiz_attempts SET answers = @answers
WHERE id = @id AND user_id = @user_id AND submitted_at IS NULL AND (deadline IS NULL OR deadline > now());

-- name: FinishAttempt :exec
UPDATE quiz_attempts SET submitted_at = least(now(), coalesce(deadline, now())), answers = @answers, score = @score, passed = @passed
WHERE id = @id;

-- name: ExpiredAttempts :many
SELECT id, user_id, course_id FROM quiz_attempts WHERE submitted_at IS NULL AND deadline < now() - interval '1 minute' ORDER BY deadline LIMIT 1000;

-- name: LearnerAttempts :many
SELECT a.id, l.title, a.started_at, a.submitted_at, a.score, a.passed, a.forgiven
FROM quiz_attempts a JOIN published_lessons l ON l.course_id = a.course_id AND l.lesson_id = a.lesson_id
WHERE a.user_id = @user_id AND a.course_id = @course_id ORDER BY a.id DESC LIMIT 200;

-- name: ForgiveAttempts :execrows
-- Lets the learner start again from zero. Finished attempts stay on record.
UPDATE quiz_attempts SET forgiven = true
WHERE user_id = @user_id AND course_id = @course_id AND submitted_at IS NOT NULL AND NOT passed AND NOT forgiven AND NOT archived;
