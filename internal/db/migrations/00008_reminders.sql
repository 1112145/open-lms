-- +goose Up
ALTER TABLE branches
  -- Learners are reminded this many days before a due date.
  ADD COLUMN reminder_days int[] NOT NULL DEFAULT '{7,1}',
  -- While a course is overdue, learners and their managers hear about it every so many days. 0
  -- means never.
  ADD COLUMN overdue_every int NOT NULL DEFAULT 7 CHECK (overdue_every >= 0);
-- The last day on which the learner was reminded of this course.
ALTER TABLE enrollments ADD COLUMN reminded_on date;
CREATE INDEX enrollments_due ON enrollments (due_at) WHERE completed_at IS NULL;

-- +goose Down
DROP INDEX enrollments_due;
ALTER TABLE enrollments DROP COLUMN reminded_on;
ALTER TABLE branches DROP COLUMN overdue_every, DROP COLUMN reminder_days;
