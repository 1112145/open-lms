-- +goose Up
CREATE TABLE files (
  -- Random, because knowing the id is what lets a signed-in user of the branch open the file.
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  branch_id bigint NOT NULL REFERENCES branches,
  uploaded_by bigint NOT NULL REFERENCES users,
  name text NOT NULL,
  content_type text NOT NULL,
  size bigint NOT NULL CHECK (size > 0),
  -- False until the upload has finished and its size has been checked.
  ready boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX files_unfinished ON files (created_at) WHERE NOT ready;

CREATE TABLE categories (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches,
  name text NOT NULL,
  UNIQUE (branch_id, name)
);

-- The first group of columns is the draft. Learners only see the published_* columns and
-- published_lessons, which publishing replaces in one step.
CREATE TABLE courses (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches,
  owner_id bigint NOT NULL REFERENCES users,
  category_id bigint REFERENCES categories,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  -- Lessons must be taken in order.
  ordered boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When the draft last changed.
  updated_at timestamptz NOT NULL DEFAULT now(),
  search text NOT NULL GENERATED ALWAYS AS (search_text(title)) STORED,

  published_at timestamptz,
  published_title text NOT NULL DEFAULT '',
  published_description text NOT NULL DEFAULT '',
  published_ordered boolean NOT NULL DEFAULT false,
  published_lesson_count int NOT NULL DEFAULT 0
);
CREATE INDEX courses_branch ON courses (branch_id, id);
CREATE INDEX courses_owner ON courses (owner_id, id);
CREATE INDEX courses_category ON courses (category_id);
CREATE INDEX courses_search ON courses USING gin (search public.gin_trgm_ops);

CREATE TABLE chapters (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  position int NOT NULL,
  title text NOT NULL
);
CREATE INDEX chapters_course ON chapters (course_id, position);

CREATE TABLE lessons (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  chapter_id bigint NOT NULL REFERENCES chapters,
  position int NOT NULL,
  title text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('page', 'file', 'embed')),
  -- Clean HTML. For files and embedded pages it is an optional text above the content.
  body text NOT NULL DEFAULT '',
  file_id uuid REFERENCES files,
  url text NOT NULL DEFAULT '',
  -- A video or audio file must be played before the lesson can be completed.
  must_play boolean NOT NULL DEFAULT false
);
CREATE INDEX lessons_course ON lessons (course_id, position);
CREATE INDEX lessons_chapter ON lessons (chapter_id, position);
CREATE INDEX lessons_file ON lessons (file_id);

CREATE TABLE published_lessons (
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  -- Same id as the draft lesson, which may have been deleted since.
  lesson_id bigint NOT NULL,
  position int NOT NULL,
  chapter_title text NOT NULL,
  title text NOT NULL,
  kind text NOT NULL,
  body text NOT NULL,
  file_id uuid REFERENCES files,
  url text NOT NULL,
  must_play boolean NOT NULL,
  PRIMARY KEY (course_id, lesson_id)
);
CREATE INDEX published_lessons_position ON published_lessons (course_id, position);
CREATE INDEX published_lessons_file ON published_lessons (file_id);

CREATE TABLE groups (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches,
  name text NOT NULL,
  search text NOT NULL GENERATED ALWAYS AS (search_text(name)) STORED,
  UNIQUE (branch_id, name)
);
CREATE INDEX groups_search ON groups USING gin (search public.gin_trgm_ops);

CREATE TABLE group_members (
  group_id bigint NOT NULL REFERENCES groups ON DELETE CASCADE,
  user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  PRIMARY KEY (group_id, user_id)
);
CREATE INDEX group_members_user ON group_members (user_id);

-- Courses that everyone who joins the group later receives too.
CREATE TABLE group_courses (
  group_id bigint NOT NULL REFERENCES groups ON DELETE CASCADE,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  due_at timestamptz,
  PRIMARY KEY (group_id, course_id)
);
CREATE INDEX group_courses_course ON group_courses (course_id);

CREATE TABLE enrollments (
  user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  assigned_at timestamptz NOT NULL DEFAULT now(),
  due_at timestamptz,
  -- Kept up to date when a lesson is completed or the course is published, so that lists and
  -- reports do not have to count progress rows.
  lessons_done int NOT NULL DEFAULT 0,
  last_lesson_id bigint,
  completed_at timestamptz,
  PRIMARY KEY (user_id, course_id)
);
CREATE INDEX enrollments_course ON enrollments (course_id, user_id);

-- Survives when a course is unassigned, so that assigning it again continues where the
-- learner stopped.
CREATE TABLE lesson_progress (
  user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  lesson_id bigint NOT NULL,
  completed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, course_id, lesson_id)
);
CREATE INDEX lesson_progress_course ON lesson_progress (course_id, lesson_id);

-- +goose Down
DROP TABLE lesson_progress, enrollments, group_courses, group_members, groups,
  published_lessons, lessons, chapters, courses, categories, files;
