-- +goose Up
-- Several courses that are assigned and completed together. A path has no draft: changes reach
-- the people who have it at once.
CREATE TABLE paths (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches,
  owner_id bigint NOT NULL REFERENCES users,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  -- Courses must be taken in order.
  ordered boolean NOT NULL DEFAULT true,
  -- How many days people have when the path is assigned without a due date. Null means no limit.
  due_days int CHECK (due_days > 0)
);
CREATE INDEX paths_branch ON paths (branch_id, name);
CREATE INDEX paths_owner ON paths (owner_id);

CREATE TABLE path_courses (
  path_id bigint NOT NULL REFERENCES paths ON DELETE CASCADE,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  position int NOT NULL,
  PRIMARY KEY (path_id, course_id)
);
CREATE INDEX path_courses_course ON path_courses (course_id);

CREATE TABLE path_enrollments (
  user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  path_id bigint NOT NULL REFERENCES paths ON DELETE CASCADE,
  assigned_at timestamptz NOT NULL DEFAULT now(),
  due_at timestamptz,
  -- Stays when the path gets more courses or a course has to be renewed later.
  completed_at timestamptz,
  PRIMARY KEY (user_id, path_id)
);
CREATE INDEX path_enrollments_path ON path_enrollments (path_id, user_id);

-- Paths that everyone who joins the group later receives too.
CREATE TABLE group_paths (
  group_id bigint NOT NULL REFERENCES groups ON DELETE CASCADE,
  path_id bigint NOT NULL REFERENCES paths ON DELETE CASCADE,
  due_at timestamptz,
  PRIMARY KEY (group_id, path_id)
);
CREATE INDEX group_paths_path ON group_paths (path_id);

-- The path that gave someone the course. Null when it was assigned by itself.
ALTER TABLE enrollments ADD COLUMN path_id bigint REFERENCES paths ON DELETE SET NULL;
CREATE INDEX enrollments_path ON enrollments (path_id, user_id) WHERE path_id IS NOT NULL;

ALTER TABLE courses
  -- The courses that have to be completed before this one. They are all published, and
  -- published courses are never deleted.
  ADD COLUMN requires bigint[] NOT NULL DEFAULT '{}',
  -- How many days people have when the course is assigned without a due date.
  ADD COLUMN due_days int CHECK (due_days > 0),
  ADD COLUMN published_requires bigint[] NOT NULL DEFAULT '{}',
  ADD COLUMN published_due_days int;

-- +goose Down
ALTER TABLE courses DROP COLUMN requires, DROP COLUMN due_days, DROP COLUMN published_requires, DROP COLUMN published_due_days;
ALTER TABLE enrollments DROP COLUMN path_id;
DROP TABLE group_paths, path_enrollments, path_courses, paths;
