-- +goose Up
-- What happens on its own when someone joins a group or completes a course or path. A rule
-- without any of them applies to new accounts.
CREATE TABLE rules (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches,
  on_group_id bigint REFERENCES groups ON DELETE CASCADE,
  on_course_id bigint REFERENCES courses ON DELETE CASCADE,
  on_path_id bigint REFERENCES paths ON DELETE CASCADE,
  -- What the person gets: a course, a path or a group.
  course_id bigint REFERENCES courses ON DELETE CASCADE,
  path_id bigint REFERENCES paths ON DELETE CASCADE,
  group_id bigint REFERENCES groups ON DELETE CASCADE,
  CHECK (num_nonnulls(on_group_id, on_course_id, on_path_id) <= 1),
  CHECK (num_nonnulls(course_id, path_id, group_id) = 1),
  UNIQUE NULLS NOT DISTINCT (branch_id, on_group_id, on_course_id, on_path_id, course_id, path_id, group_id)
);

-- +goose Down
DROP TABLE rules;
