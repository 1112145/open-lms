-- +goose Up
-- Quizzes are no longer the only lessons with settings. See quiz.Settings and survey.Settings.
ALTER TABLE lessons RENAME COLUMN quiz TO settings;
ALTER TABLE lessons DROP CONSTRAINT lessons_kind_check, ADD CHECK (kind IN ('page', 'file', 'embed', 'quiz', 'survey'));
-- See quiz.Published, which has its own copy of the questions, and survey.Settings.
ALTER TABLE published_lessons RENAME COLUMN quiz TO settings;

CREATE TABLE survey_responses (
  -- Named responses have IDs in the order of time. Those of anonymous ones are random, because
  -- the order could reveal who wrote them.
  id uuid PRIMARY KEY,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  lesson_id bigint NOT NULL,
  -- Both are null when the survey is anonymous.
  user_id bigint REFERENCES users ON DELETE CASCADE,
  submitted_at timestamptz,
  -- See survey.Answers.
  answers jsonb NOT NULL
);
CREATE INDEX survey_responses_lesson ON survey_responses (course_id, lesson_id, id);
CREATE INDEX survey_responses_user ON survey_responses (user_id);

-- +goose Down
DROP TABLE survey_responses;
DELETE FROM published_lessons WHERE kind = 'survey';
DELETE FROM lessons WHERE kind = 'survey';
ALTER TABLE published_lessons RENAME COLUMN settings TO quiz;
ALTER TABLE lessons DROP CONSTRAINT lessons_kind_check, ADD CHECK (kind IN ('page', 'file', 'embed', 'quiz'));
ALTER TABLE lessons RENAME COLUMN settings TO quiz;
