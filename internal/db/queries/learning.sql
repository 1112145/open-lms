-- name: MyCourses :many
-- renew_before is set when the course was assigned again because a certificate expires then.
SELECT c.id, c.published_title AS title, c.published_description AS description, c.published_lesson_count AS lesson_count,
  e.lessons_done, e.due_at, e.completed_at, c.published_category AS category,
  coalesce((SELECT x.code FROM certificates x WHERE x.user_id = e.user_id AND x.course_id = e.course_id
    AND e.completed_at IS NOT NULL ORDER BY x.issued_at DESC LIMIT 1), '')::text AS certificate,
  r.expires_at AS renew_before, e.path_id, c.published_requires AS requires,
  (e.lessons_done > 0 OR e.last_lesson_id IS NOT NULL)::boolean AS started, e.handed_in
FROM enrollments e JOIN courses c ON c.id = e.course_id
LEFT JOIN certificates r ON r.user_id = e.user_id AND r.course_id = e.course_id AND r.renewed_at = e.assigned_at
WHERE e.user_id = @user_id AND c.published_at IS NOT NULL
ORDER BY (e.completed_at IS NOT NULL), e.due_at NULLS LAST, c.id;

-- name: MyCourse :one
SELECT c.id, c.published_title AS title, c.published_description AS description, c.published_ordered AS ordered,
  c.published_lesson_count AS lesson_count, e.lessons_done, e.last_lesson_id, e.due_at, e.completed_at,
  coalesce((SELECT x.code FROM certificates x WHERE x.user_id = e.user_id AND x.course_id = e.course_id
    AND e.completed_at IS NOT NULL ORDER BY x.issued_at DESC LIMIT 1), '')::text AS certificate,
  r.expires_at AS renew_before, e.handed_in
FROM enrollments e JOIN courses c ON c.id = e.course_id
LEFT JOIN certificates r ON r.user_id = e.user_id AND r.course_id = e.course_id AND r.renewed_at = e.assigned_at
WHERE e.user_id = @user_id AND e.course_id = @course_id AND c.published_at IS NOT NULL;

-- name: MyLessons :many
SELECT l.lesson_id AS id, l.chapter_title, l.title, l.kind, coalesce(f.content_type, '') AS content_type,
  (p.lesson_id IS NOT NULL)::boolean AS done
FROM published_lessons l LEFT JOIN files f ON f.id = l.file_id
LEFT JOIN lesson_progress p ON p.user_id = @user_id AND p.course_id = l.course_id AND p.lesson_id = l.lesson_id
WHERE l.course_id = @course_id ORDER BY l.position;

-- name: PublishedLesson :one
SELECT l.course_id, l.lesson_id, l.position, l.chapter_title, l.title, l.kind, l.body, l.file_id, l.url, l.must_play, l.settings,
  coalesce(f.name, '') AS file_name, coalesce(f.content_type, '') AS content_type, f.view
FROM published_lessons l LEFT JOIN files f ON f.id = l.file_id
WHERE l.course_id = @course_id AND l.lesson_id = @lesson_id;

-- name: SetLastLesson :exec
UPDATE enrollments SET last_lesson_id = @lesson_id WHERE user_id = @user_id AND course_id = @course_id;

-- name: LockEnrollment :one
-- Taken before counting, so that two lessons completed at once are both counted.
SELECT course_id FROM enrollments WHERE user_id = @user_id AND course_id = @course_id FOR UPDATE;

-- name: CompleteLesson :execrows
INSERT INTO lesson_progress (user_id, course_id, lesson_id) VALUES (@user_id, @course_id, @lesson_id)
ON CONFLICT DO NOTHING;

-- name: CountLesson :one
-- Returns true when this lesson completed the course.
UPDATE enrollments e SET lessons_done = e.lessons_done + 1,
  completed_at = coalesce(e.completed_at, CASE WHEN e.lessons_done + 1 >= c.published_lesson_count THEN now() END)
FROM courses c WHERE c.id = e.course_id AND e.user_id = @user_id AND e.course_id = @course_id
RETURNING coalesce(e.completed_at = now(), false)::boolean AS completed;
