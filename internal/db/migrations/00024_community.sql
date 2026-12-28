-- +goose Up
ALTER TABLE branches ADD COLUMN leaderboard boolean NOT NULL DEFAULT false;
CREATE TABLE course_skills (
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  skill text NOT NULL,
  roles text[] NOT NULL,
  PRIMARY KEY (course_id,skill)
);
-- A private message is visible to the named learner and the course's editors.
-- Public entries with a rating are reviews. Others are discussion posts.
CREATE TABLE course_posts (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  author_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  learner_id bigint REFERENCES users ON DELETE CASCADE,
  body text NOT NULL,
  rating int NOT NULL DEFAULT 0 CHECK (rating BETWEEN 0 AND 5),
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK (rating = 0 OR learner_id IS NULL)
);
CREATE INDEX course_posts_list ON course_posts (course_id, id DESC);
CREATE UNIQUE INDEX course_reviews ON course_posts (course_id, author_id) WHERE rating > 0;

-- +goose Down
DROP TABLE course_posts, course_skills;
ALTER TABLE branches DROP COLUMN leaderboard;
