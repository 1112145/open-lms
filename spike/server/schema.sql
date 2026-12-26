-- Sample data: 10,000 learners, 200 courses, 4,000 lessons, 200,000 enrolments, about 2 million progress rows.
DROP TABLE IF EXISTS lesson_progress, enrollments, lessons, courses, users;
CREATE TABLE users (id bigint PRIMARY KEY, name text NOT NULL);
CREATE TABLE courses (id bigint PRIMARY KEY, title text NOT NULL);
CREATE TABLE lessons (id bigint PRIMARY KEY, course_id bigint NOT NULL REFERENCES courses, position int NOT NULL);
CREATE TABLE enrollments (user_id bigint NOT NULL, course_id bigint NOT NULL, due_at timestamptz, PRIMARY KEY (user_id, course_id));
CREATE TABLE lesson_progress (user_id bigint NOT NULL, course_id bigint NOT NULL, lesson_id bigint NOT NULL, completed_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (user_id, course_id, lesson_id));
CREATE INDEX lessons_course_position ON lessons (course_id, position);
INSERT INTO users SELECT i, 'Learner ' || i FROM generate_series(1, 10000) i;
INSERT INTO courses SELECT i, 'Course ' || i FROM generate_series(1, 200) i;
INSERT INTO lessons SELECT (c - 1) * 20 + p, c, p FROM generate_series(1, 200) c, generate_series(1, 20) p;
INSERT INTO enrollments SELECT u, ((u * 7 + k * 10) % 200) + 1, now() + interval '30 days' FROM generate_series(1, 10000) u, generate_series(0, 19) k;
INSERT INTO lesson_progress SELECT e.user_id, e.course_id, l.id, now() FROM enrollments e JOIN lessons l USING (course_id) WHERE l.position <= (e.user_id + e.course_id) % 21;
VACUUM ANALYZE;
