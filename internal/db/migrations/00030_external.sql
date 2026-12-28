-- +goose Up
ALTER TABLE lessons DROP CONSTRAINT lessons_kind_check,
 ADD CHECK(kind IN ('page','file','embed','quiz','survey','assignment','scorm','lti','cmi5'));

CREATE TABLE lti_hints (
 user_id bigint NOT NULL,
 course_id bigint NOT NULL,
 lesson_id bigint NOT NULL,
 hint bytea NOT NULL UNIQUE,
 expires_at timestamptz NOT NULL,
 PRIMARY KEY (user_id,course_id,lesson_id),
 FOREIGN KEY(user_id,course_id) REFERENCES enrollments ON DELETE CASCADE
);

-- +goose Down
DROP TABLE lti_hints;
-- Preserve lesson IDs, introductory text and progress on downgrade.
UPDATE lessons SET kind='page',url='' WHERE kind IN ('lti','cmi5');
UPDATE published_lessons SET kind='page',url='' WHERE kind IN ('lti','cmi5');
ALTER TABLE lessons DROP CONSTRAINT lessons_kind_check,
 ADD CHECK(kind IN ('page','file','embed','quiz','survey','assignment','scorm'));
