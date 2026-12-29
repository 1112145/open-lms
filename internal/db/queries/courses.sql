-- name: ListCourses :many
-- Only the owner's courses when owner_id is given.
SELECT c.id, c.title, c.published_at, c.updated_at, u.name AS owner_name, coalesce(k.name, '') AS category,
  (SELECT count(*) FROM lessons l WHERE l.course_id = c.id)::int AS lessons
FROM courses c JOIN users u ON u.id = c.owner_id LEFT JOIN categories k ON k.id = c.category_id
WHERE c.branch_id = @branch_id AND c.id < @before_id
  AND (sqlc.narg('owner_id')::bigint IS NULL OR c.owner_id = sqlc.narg('owner_id'))
ORDER BY c.id DESC LIMIT @max_rows;

-- name: SearchCourses :many
SELECT c.id, c.title, c.published_at, c.updated_at, u.name AS owner_name, coalesce(k.name, '') AS category,
  (SELECT count(*) FROM lessons l WHERE l.course_id = c.id)::int AS lessons
FROM courses c JOIN users u ON u.id = c.owner_id LEFT JOIN categories k ON k.id = c.category_id
WHERE c.branch_id = @branch_id AND c.id < @before_id
  AND (sqlc.narg('owner_id')::bigint IS NULL OR c.owner_id = sqlc.narg('owner_id'))
  AND c.search LIKE '%' || search_text(@query::text) || '%'
ORDER BY c.id DESC LIMIT @max_rows;

-- name: CourseInBranch :one
SELECT * FROM courses WHERE id = @id AND branch_id = @branch_id;

-- name: LockCourse :one
SELECT id, branch_id, published_title, published_requires, published_due_days FROM courses WHERE id = @id FOR NO KEY UPDATE;

-- name: CreateCourse :one
INSERT INTO courses (branch_id, owner_id, title) VALUES (@branch_id, @owner_id, @title) RETURNING id;

-- name: UpdateCourse :exec
UPDATE courses SET title = @title, description = @description, ordered = @ordered,
  category_id = sqlc.narg('category_id'), certificate_id = sqlc.narg('certificate_id'), valid_months = sqlc.narg('valid_months'),
  reassign_days = sqlc.narg('reassign_days'), requires = @requires, due_days = sqlc.narg('due_days'), updated_at = now()
WHERE id = @id;

-- name: TouchCourse :exec
UPDATE courses SET updated_at = now() WHERE id = @id;

-- name: DeleteDraftCourse :execrows
DELETE FROM courses WHERE id = @id AND published_at IS NULL;

-- name: ListCategories :many
SELECT name FROM categories WHERE branch_id = @branch_id ORDER BY name;

-- name: EnsureCategory :one
INSERT INTO categories (branch_id, name) VALUES (@branch_id, @name)
ON CONFLICT (branch_id, name) DO UPDATE SET name = excluded.name RETURNING id;

-- name: DeleteEmptyCategories :exec
DELETE FROM categories k WHERE k.branch_id = @branch_id
  AND NOT EXISTS (SELECT FROM courses c WHERE c.category_id = k.id);

-- name: CategoryName :one
SELECT name FROM categories WHERE id = @id;

-- name: ListChapters :many
SELECT id, title FROM chapters WHERE course_id = @course_id ORDER BY position;

-- name: CreateChapter :one
INSERT INTO chapters (course_id, position, title) VALUES (@course_id, @position, @title) RETURNING id;

-- name: UpdateChapter :execrows
UPDATE chapters SET position = @position, title = @title WHERE id = @id AND course_id = @course_id;

-- name: DeleteOtherChapters :exec
DELETE FROM chapters WHERE course_id = @course_id AND NOT (id = ANY(@keep::bigint[]));

-- name: ListLessons :many
SELECT l.id, l.chapter_id, l.title, l.kind, coalesce(f.content_type, '') AS content_type
FROM lessons l LEFT JOIN files f ON f.id = l.file_id WHERE l.course_id = @course_id ORDER BY l.position;

-- name: MoveLesson :exec
UPDATE lessons SET chapter_id = @chapter_id, position = @position WHERE id = @id AND course_id = @course_id;

-- name: CreateLesson :one
INSERT INTO lessons (course_id, chapter_id, position, title, kind)
SELECT c.course_id, c.id, coalesce((SELECT max(l.position) FROM lessons l WHERE l.course_id = c.course_id), 0) + 1, @title, @kind
FROM chapters c WHERE c.id = @chapter_id AND c.course_id = @course_id
RETURNING id;

-- name: Lesson :one
SELECT * FROM lessons WHERE id = @id AND course_id = @course_id;

-- name: UpdateLesson :execrows
UPDATE lessons SET title = @title, body = @body, file_id = sqlc.narg('file_id'), url = @url, must_play = @must_play
WHERE id = @id AND course_id = @course_id;

-- name: SetLessonSettings :exec
UPDATE lessons SET settings = @settings WHERE id = @id AND course_id = @course_id;

-- name: DeleteLesson :execrows
DELETE FROM lessons WHERE id = @id AND course_id = @course_id;

-- name: IncompleteLessons :many
-- Lessons that learners could not take, for example because the file or address is missing.
SELECT title FROM lessons
WHERE course_id = @course_id AND ((kind IN ('file', 'scorm') AND file_id IS NULL) OR (kind IN ('embed','cmi5') AND url = '')
  OR (kind = 'quiz' AND coalesce(jsonb_array_length(settings -> 'question_ids'), 0) = 0)
  OR (kind = 'survey' AND coalesce(jsonb_array_length(settings -> 'questions'), 0) = 0)
  OR (kind = 'assignment' AND body = ''))
ORDER BY position;

-- name: ClearPublishedLessons :exec
DELETE FROM published_lessons WHERE course_id = @course_id;

-- name: CopyDraftLessons :execrows
INSERT INTO published_lessons (course_id, lesson_id, position, chapter_title, title, kind, body, file_id, url, must_play, settings)
SELECT l.course_id, l.id, row_number() OVER (ORDER BY c.position, l.position), c.title, l.title, l.kind, l.body, l.file_id, l.url, l.must_play, l.settings
FROM lessons l JOIN chapters c ON c.id = l.chapter_id WHERE l.course_id = @course_id;

-- name: MarkPublished :exec
UPDATE courses SET published_at = now(), published_title = title, published_description = description,
  published_ordered = ordered, published_lesson_count = @lesson_count,
  published_category = coalesce((SELECT k.name FROM categories k WHERE k.id = courses.category_id), ''),
  published_certificate_id = certificate_id, published_valid_months = valid_months,
  published_reassign_days = CASE WHEN valid_months IS NOT NULL THEN reassign_days END,
  published_requires = requires, published_due_days = due_days
WHERE courses.id = @id;

-- name: LockEnrollments :many
-- Makes RecountProgress wait for lessons that are being completed right now.
SELECT user_id FROM enrollments WHERE course_id = @course_id ORDER BY user_id FOR UPDATE;

-- name: RecountProgress :many
-- After publishing, counts completed lessons again, because lessons may have been added or
-- removed. Someone who has completed the course stays completed. Returns the people who have
-- completed it only because of the change.
WITH counted AS (
  UPDATE enrollments e SET lessons_done = d.done,
    completed_at = coalesce(e.completed_at, CASE WHEN d.done >= @lesson_count::int THEN now() END)
  FROM (
    SELECT en.user_id, en.completed_at, count(l.lesson_id)::int AS done
    FROM enrollments en
    LEFT JOIN lesson_progress p ON p.user_id = en.user_id AND p.course_id = en.course_id
    LEFT JOIN published_lessons l ON l.course_id = p.course_id AND l.lesson_id = p.lesson_id
    WHERE en.course_id = @course_id GROUP BY en.user_id, en.completed_at
  ) d
  WHERE e.course_id = @course_id AND e.user_id = d.user_id
  RETURNING e.user_id, (e.completed_at IS NOT NULL AND d.completed_at IS NULL)::boolean AS completed
)
SELECT user_id FROM counted WHERE completed;
