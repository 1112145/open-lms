-- +goose Up
CREATE TABLE events (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- Names are copied, so that an entry still makes sense after a rename or a deletion.
  actor_id bigint REFERENCES users ON DELETE SET NULL,
  actor_name text NOT NULL,
  action text NOT NULL,
  target_name text NOT NULL,
  details jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX events_branch ON events (branch_id, id DESC);
CREATE INDEX events_actor ON events (actor_id);

ALTER TABLE branches ADD COLUMN display_name text NOT NULL DEFAULT 'Open LMS',
  ADD COLUMN color text NOT NULL DEFAULT '#0f766e' CHECK (color ~ '^#[0-9a-f]{6}$'),
  ADD COLUMN logo_id uuid REFERENCES files;
CREATE INDEX branches_logo ON branches (logo_id);

-- Reports count these for thousands of people at once, without reading the table.
CREATE INDEX enrollments_user_report ON enrollments (user_id) INCLUDE (completed_at, due_at);
DROP INDEX enrollments_course;
CREATE INDEX enrollments_course ON enrollments (course_id, user_id) INCLUDE (completed_at, due_at);

-- +goose Down
DROP INDEX enrollments_course, enrollments_user_report;
CREATE INDEX enrollments_course ON enrollments (course_id, user_id);
ALTER TABLE branches DROP COLUMN logo_id, DROP COLUMN color, DROP COLUMN display_name;
DROP TABLE events;
