-- +goose Up
ALTER TABLE courses
  -- The course is assigned again this many days before the certificate expires. Null means never.
  ADD COLUMN reassign_days int DEFAULT 30 CHECK (reassign_days >= 0),
  -- Null also when the certificates of the published course do not expire.
  ADD COLUMN published_reassign_days int;
CREATE INDEX courses_reassigned ON courses (id) WHERE published_reassign_days IS NOT NULL;

-- When the course was assigned again because of this certificate. The enrollment then has the
-- same time in assigned_at.
ALTER TABLE certificates ADD COLUMN renewed_at timestamptz;
CREATE INDEX certificates_expiring ON certificates (course_id, expires_at) WHERE renewed_at IS NULL;

-- Attempts from before the course was assigned again. They stay on record for the instructor.
ALTER TABLE quiz_attempts ADD COLUMN archived boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE quiz_attempts DROP COLUMN archived;
ALTER TABLE certificates DROP COLUMN renewed_at;
ALTER TABLE courses DROP COLUMN published_reassign_days, DROP COLUMN reassign_days;
