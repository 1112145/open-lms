-- +goose Up
-- Every question of a course, whichever quizzes use it. See quiz.Question for the content.
CREATE TABLE questions (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  content jsonb NOT NULL
);
CREATE INDEX questions_course ON questions (course_id, id);

ALTER TABLE lessons DROP CONSTRAINT lessons_kind_check,
  ADD CHECK (kind IN ('page', 'file', 'embed', 'quiz')),
  -- See quiz.Settings. Only quizzes have this.
  ADD COLUMN quiz jsonb;
-- See quiz.Published. It holds its own copy of the questions.
ALTER TABLE published_lessons ADD COLUMN quiz jsonb;

CREATE TABLE quiz_attempts (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  lesson_id bigint NOT NULL,
  started_at timestamptz NOT NULL DEFAULT now(),
  deadline timestamptz,
  submitted_at timestamptz,
  -- The questions as this learner got them, with the answers. See quiz.Paper.
  paper jsonb NOT NULL,
  answers jsonb NOT NULL DEFAULT '[]',
  score int CHECK (score BETWEEN 0 AND 100),
  passed boolean NOT NULL DEFAULT false,
  -- Set when an instructor allows another attempt. It then no longer counts to the limit.
  forgiven boolean NOT NULL DEFAULT false
);
CREATE UNIQUE INDEX quiz_attempts_open ON quiz_attempts (user_id, course_id, lesson_id) WHERE submitted_at IS NULL;
CREATE INDEX quiz_attempts_learner ON quiz_attempts (user_id, course_id, lesson_id);
CREATE INDEX quiz_attempts_course ON quiz_attempts (course_id);
CREATE INDEX quiz_attempts_deadline ON quiz_attempts (deadline) WHERE submitted_at IS NULL;

-- +goose Down
DROP TABLE quiz_attempts, questions;
ALTER TABLE published_lessons DROP COLUMN quiz;
DELETE FROM lessons WHERE kind = 'quiz';
ALTER TABLE lessons DROP COLUMN quiz, DROP CONSTRAINT lessons_kind_check, ADD CHECK (kind IN ('page', 'file', 'embed'));
