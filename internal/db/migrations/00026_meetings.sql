-- +goose Up
CREATE TABLE meetings (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  title text NOT NULL,
  starts_at timestamptz NOT NULL,
  minutes int NOT NULL CHECK (minutes BETWEEN 1 AND 1440),
  provider text NOT NULL CHECK (provider IN ('link','zoom','teams')),
  join_url text NOT NULL
);
CREATE INDEX meetings_schedule ON meetings(course_id,starts_at);
CREATE TABLE attendance (
  meeting_id bigint NOT NULL REFERENCES meetings ON DELETE CASCADE,
  user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  PRIMARY KEY (meeting_id,user_id)
);
-- +goose Down
DROP TABLE attendance,meetings;
