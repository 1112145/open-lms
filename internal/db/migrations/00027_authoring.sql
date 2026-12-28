-- +goose Up
CREATE TABLE authored_courses (
  course_id bigint PRIMARY KEY REFERENCES courses ON DELETE CASCADE,
  source_id bigint REFERENCES courses ON DELETE SET NULL,
  locale text NOT NULL CHECK (locale IN ('vi','en')),
  reviewed_by bigint REFERENCES users,
  reviewed_at timestamptz
);
CREATE INDEX authored_source ON authored_courses(source_id);
-- +goose Down
DROP TABLE authored_courses;
