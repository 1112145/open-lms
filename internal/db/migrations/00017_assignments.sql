-- +goose Up
ALTER TABLE lessons DROP CONSTRAINT lessons_kind_check,
  ADD CHECK (kind IN ('page', 'file', 'embed', 'quiz', 'survey', 'assignment'));

-- What learners hand in for assignments. Graded work stays on record.
CREATE TABLE submissions (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  lesson_id bigint NOT NULL,
  -- Changes when the learner replaces work that has not been graded yet.
  submitted_at timestamptz NOT NULL,
  body text NOT NULL,
  graded_at timestamptz,
  graded_by bigint REFERENCES users,
  score int CHECK (score BETWEEN 0 AND 100),
  passed boolean NOT NULL DEFAULT false,
  feedback text NOT NULL DEFAULT '',
  -- From before the course was assigned again, or of a lesson that is gone. It no longer counts.
  archived boolean NOT NULL DEFAULT false,
  waiting boolean NOT NULL GENERATED ALWAYS AS (graded_at IS NULL AND NOT archived) STORED
);
CREATE UNIQUE INDEX submissions_waiting ON submissions (course_id, user_id, lesson_id) WHERE waiting;
CREATE INDEX submissions_learner ON submissions (user_id, course_id, lesson_id);
CREATE INDEX submissions_course ON submissions (course_id, id);

-- Work of this learner waits for a grade. Until then nobody is reminded or overdue. Stored here,
-- because reports look at it for thousands of people at once.
ALTER TABLE enrollments ADD COLUMN handed_in boolean NOT NULL DEFAULT false;
DROP INDEX enrollments_course, enrollments_user_report;
CREATE INDEX enrollments_course ON enrollments (course_id, user_id) INCLUDE (completed_at, due_at, handed_in);
CREATE INDEX enrollments_user_report ON enrollments (user_id) INCLUDE (completed_at, due_at, handed_in);

ALTER TABLE files
  -- Set for files that a learner hands in. Only the learner and the people who can edit this
  -- course may open them.
  ADD COLUMN course_id bigint REFERENCES courses ON DELETE CASCADE,
  -- Null until the learner has handed the file in.
  ADD COLUMN submission_id bigint REFERENCES submissions ON DELETE CASCADE;
CREATE INDEX files_submission ON files (submission_id);
DROP INDEX files_unfinished;
CREATE INDEX files_unused ON files (created_at) WHERE NOT ready OR (course_id IS NOT NULL AND submission_id IS NULL);

-- The last day on which this author of courses heard that there is work to grade.
ALTER TABLE users ADD COLUMN told_to_grade_on date;

-- +goose Down
ALTER TABLE users DROP COLUMN told_to_grade_on;
DROP INDEX files_unused;
CREATE INDEX files_unfinished ON files (created_at) WHERE NOT ready;
ALTER TABLE files DROP COLUMN submission_id, DROP COLUMN course_id;
DROP INDEX enrollments_course, enrollments_user_report;
CREATE INDEX enrollments_course ON enrollments (course_id, user_id) INCLUDE (completed_at, due_at);
CREATE INDEX enrollments_user_report ON enrollments (user_id) INCLUDE (completed_at, due_at);
ALTER TABLE enrollments DROP COLUMN handed_in;
DROP TABLE submissions;
DELETE FROM published_lessons WHERE kind = 'assignment';
DELETE FROM lessons WHERE kind = 'assignment';
ALTER TABLE lessons DROP CONSTRAINT lessons_kind_check, ADD CHECK (kind IN ('page', 'file', 'embed', 'quiz', 'survey'));
