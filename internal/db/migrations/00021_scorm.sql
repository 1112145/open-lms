-- +goose Up
ALTER TABLE lessons DROP CONSTRAINT lessons_kind_check,
  ADD CHECK (kind IN ('page', 'file', 'embed', 'quiz', 'survey', 'assignment', 'scorm'));

-- The original ZIP and extracted files all use opaque storage keys.
CREATE TABLE scorm_packages (
  file_id uuid PRIMARY KEY REFERENCES files ON DELETE CASCADE,
  manifest jsonb NOT NULL
);
CREATE TABLE scorm_assets (
  file_id uuid NOT NULL REFERENCES scorm_packages ON DELETE CASCADE,
  path text NOT NULL,
  object_id uuid NOT NULL,
  PRIMARY KEY (file_id, path)
);
CREATE TABLE scorm_runs (
  user_id bigint NOT NULL,
  course_id bigint NOT NULL,
  lesson_id bigint NOT NULL,
  file_id uuid NOT NULL REFERENCES scorm_packages ON DELETE CASCADE,
  assigned_at timestamptz NOT NULL,
  item int NOT NULL,
  token uuid UNIQUE NOT NULL DEFAULT gen_random_uuid(),
  expires_at timestamptz NOT NULL DEFAULT now() + interval '12 hours',
  state jsonb,
  completed boolean NOT NULL DEFAULT false,
  PRIMARY KEY (user_id, course_id, lesson_id, item),
  FOREIGN KEY (user_id, course_id) REFERENCES enrollments ON DELETE CASCADE
);

-- +goose Down
DROP TABLE scorm_runs, scorm_assets, scorm_packages;
-- Keep the uploaded ZIP available on downgrade, together with existing progress.
UPDATE published_lessons SET kind='file' WHERE kind='scorm';
UPDATE lessons SET kind='file' WHERE kind='scorm';
ALTER TABLE lessons DROP CONSTRAINT lessons_kind_check,
  ADD CHECK (kind IN ('page', 'file', 'embed', 'quiz', 'survey', 'assignment'));
