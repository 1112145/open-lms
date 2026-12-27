-- name: ListPaths :many
-- Only the owner's paths when owner_id is given.
SELECT p.id, p.name, u.name AS owner_name, (SELECT count(*) FROM path_courses k WHERE k.path_id = p.id)::int AS courses
FROM paths p JOIN users u ON u.id = p.owner_id
WHERE p.branch_id = @branch_id AND (sqlc.narg('owner_id')::bigint IS NULL OR p.owner_id = sqlc.narg('owner_id'))
ORDER BY p.name, p.id;

-- name: PathInBranch :one
SELECT * FROM paths WHERE id = @id AND branch_id = @branch_id;

-- name: LockPath :one
SELECT due_days FROM paths WHERE id = @id FOR NO KEY UPDATE;

-- name: CreatePath :one
INSERT INTO paths (branch_id, owner_id, name) VALUES (@branch_id, @owner_id, @name) RETURNING id;

-- name: UpdatePath :exec
UPDATE paths SET name = @name, description = @description, ordered = @ordered, due_days = sqlc.narg('due_days') WHERE id = @id;

-- name: DeletePath :exec
DELETE FROM paths WHERE id = @id;

-- name: ListPathCourses :many
SELECT c.id, c.title FROM path_courses k JOIN courses c ON c.id = k.course_id WHERE k.path_id = @path_id ORDER BY k.position;

-- name: ClearPathCourses :exec
DELETE FROM path_courses WHERE path_id = @path_id;

-- name: SetPathCourses :exec
INSERT INTO path_courses (path_id, course_id, position)
SELECT @path_id, c.id, c.position FROM unnest(@course_ids::bigint[]) WITH ORDINALITY AS c(id, position);

-- name: RequiredCourses :many
-- What has to be completed before these courses, directly or through others.
WITH RECURSIVE required AS (
  SELECT r.id FROM courses c CROSS JOIN LATERAL unnest(c.published_requires) AS r(id) WHERE c.id = ANY(@course_ids::bigint[])
  UNION
  SELECT r.id FROM required q JOIN courses c ON c.id = q.id CROSS JOIN LATERAL unnest(c.published_requires) AS r(id)
)
SELECT required.id::bigint AS id FROM required ORDER BY required.id;

-- name: RequiresLoop :one
-- Whether these requirements would make the course wait for itself, now or once the drafts of
-- other courses are published.
WITH RECURSIVE required AS (
  SELECT unnest(@requires::bigint[]) AS id
  UNION
  SELECT r.id FROM required q JOIN courses c ON c.id = q.id CROSS JOIN LATERAL unnest(c.requires || c.published_requires) AS r(id)
)
SELECT EXISTS (SELECT FROM required WHERE required.id = @id::bigint);

-- name: LockBranch :exec
SELECT FROM branches WHERE id = @id FOR NO KEY UPDATE;

-- name: CourseTitles :many
SELECT id, title FROM courses WHERE id = ANY(@ids::bigint[]) ORDER BY title, id;

-- name: CoursesInBranch :many
SELECT id, owner_id, published_at FROM courses WHERE id = ANY(@ids::bigint[]) AND branch_id = @branch_id;

-- name: NotStarted :many
SELECT user_id FROM enrollments
WHERE course_id = @course_id AND completed_at IS NULL AND lessons_done = 0 AND last_lesson_id IS NULL ORDER BY user_id;

-- name: LockEnrollmentsOf :exec
-- Waits for courses that these people are completing right now.
SELECT FROM enrollments WHERE user_id = ANY(@user_ids::bigint[]) AND course_id = ANY(@course_ids::bigint[])
ORDER BY user_id, course_id FOR UPDATE;

-- name: EnrollInPath :many
-- Returns only the people who did not have the path yet.
INSERT INTO path_enrollments (user_id, path_id, due_at) SELECT unnest(@user_ids::bigint[]), @path_id, sqlc.narg('due_at')
ON CONFLICT DO NOTHING RETURNING user_id;

-- name: SetPathDueDate :exec
-- The courses that people got through the path are due on the same day.
WITH changed AS (
  UPDATE path_enrollments p SET due_at = sqlc.narg('due_at')
  WHERE p.path_id = @path_id::bigint AND p.user_id = ANY(@user_ids::bigint[]) AND p.completed_at IS NULL
)
UPDATE enrollments e SET due_at = sqlc.narg('due_at')
WHERE e.path_id = @path_id::bigint AND e.user_id = ANY(@user_ids::bigint[]) AND e.completed_at IS NULL;

-- name: LockPathLearners :many
-- The people who have not completed the path.
SELECT user_id FROM path_enrollments WHERE path_id = @path_id AND completed_at IS NULL ORDER BY user_id FOR UPDATE;

-- name: LockOpenPaths :exec
-- Taken before CompletePaths, so that of two courses completed at once the second one counts both.
SELECT FROM path_enrollments WHERE user_id = ANY(@user_ids::bigint[]) AND completed_at IS NULL ORDER BY user_id, path_id FOR UPDATE;

-- name: CompletePaths :many
-- Completes the paths in which these people have completed every course that they have.
WITH done AS (
  UPDATE path_enrollments p SET completed_at = now()
  WHERE p.user_id = ANY(@user_ids::bigint[]) AND p.completed_at IS NULL AND (
    SELECT count(*) > 0 AND count(*) = count(e.completed_at)
    FROM path_courses k JOIN enrollments e ON e.course_id = k.course_id
    WHERE k.path_id = p.path_id AND e.user_id = p.user_id
  )
  RETURNING p.user_id, p.path_id
), logged AS (
  INSERT INTO events (branch_id, actor_id, actor_name, action, target_name)
  SELECT u.branch_id, u.id, u.name, 'path.completed', p.name
  FROM done d JOIN users u ON u.id = d.user_id JOIN paths p ON p.id = d.path_id
)
SELECT user_id, path_id FROM done;

-- name: LeavePath :execrows
DELETE FROM path_enrollments WHERE path_id = @path_id AND user_id = @user_id;

-- name: HandOverCourses :exec
-- Courses that people got through this path, but that it no longer gives them, stay if another
-- of their paths has them too.
UPDATE enrollments e SET path_id = o.path_id
FROM path_enrollments o JOIN path_courses k ON k.path_id = o.path_id
WHERE e.path_id = @path_id::bigint AND e.user_id = ANY(@user_ids::bigint[]) AND NOT (e.course_id = ANY(@keep::bigint[]))
  AND o.user_id = e.user_id AND o.path_id <> e.path_id AND o.completed_at IS NULL AND k.course_id = e.course_id;

-- name: RemovePathCourses :exec
-- Takes away what people got through the path and have not started, unless a course from
-- elsewhere requires it.
DELETE FROM enrollments e
WHERE e.path_id = @path_id::bigint AND e.user_id = ANY(@user_ids::bigint[]) AND NOT (e.course_id = ANY(@keep::bigint[]))
  AND e.completed_at IS NULL AND e.lessons_done = 0 AND e.last_lesson_id IS NULL
  AND NOT EXISTS (
    SELECT FROM enrollments o JOIN courses c ON c.id = o.course_id
    WHERE o.user_id = e.user_id AND o.completed_at IS NULL AND o.path_id IS DISTINCT FROM e.path_id
      AND e.course_id = ANY(c.published_requires)
  );

-- name: ListPathLearners :many
SELECT u.id, u.name, u.email, p.assigned_at, p.due_at, p.completed_at, d.courses, d.courses_done
FROM path_enrollments p JOIN users u ON u.id = p.user_id CROSS JOIN LATERAL (
  SELECT count(*)::int AS courses, count(e.completed_at)::int AS courses_done
  FROM path_courses k JOIN enrollments e ON e.course_id = k.course_id WHERE k.path_id = p.path_id AND e.user_id = p.user_id
) d
WHERE p.path_id = @path_id AND p.user_id > @after_id ORDER BY p.user_id LIMIT @max_rows;

-- name: ListGroupPaths :many
SELECT p.id, p.name, g.due_at FROM group_paths g JOIN paths p ON p.id = g.path_id
WHERE g.group_id = @group_id ORDER BY p.name, p.id;

-- name: SetGroupPath :exec
INSERT INTO group_paths (group_id, path_id, due_at) VALUES (@group_id, @path_id, sqlc.narg('due_at'))
ON CONFLICT (group_id, path_id) DO UPDATE SET due_at = excluded.due_at;

-- name: RemoveGroupPath :execrows
DELETE FROM group_paths WHERE group_id = @group_id AND path_id = @path_id;

-- name: MyPaths :many
-- Only the courses that the learner has. An instructor may have taken some of them away.
SELECT p.id, p.name, p.description, p.ordered, e.due_at, e.completed_at, ARRAY(
  SELECT k.course_id FROM path_courses k JOIN enrollments n ON n.course_id = k.course_id
  WHERE k.path_id = p.id AND n.user_id = e.user_id ORDER BY k.position
)::bigint[] AS course_ids
FROM path_enrollments e JOIN paths p ON p.id = e.path_id
WHERE e.user_id = @user_id ORDER BY (e.completed_at IS NOT NULL), e.due_at NULLS LAST, p.id;

-- name: PathEmail :one
SELECT u.name, u.email, u.locale, b.domain, p.name AS path, p.description, e.due_at, ARRAY(
  SELECT c.published_title FROM path_courses k JOIN courses c ON c.id = k.course_id JOIN enrollments n ON n.course_id = c.id
  WHERE k.path_id = p.id AND n.user_id = e.user_id AND n.completed_at IS NULL ORDER BY k.position
)::text[] AS courses
FROM path_enrollments e JOIN users u ON u.id = e.user_id JOIN paths p ON p.id = e.path_id JOIN branches b ON b.id = u.branch_id
WHERE e.user_id = @user_id AND e.path_id = @path_id AND u.disabled_at IS NULL AND e.completed_at IS NULL;

-- name: PathReport :many
SELECT p.id, p.name, r.assigned, r.completed, r.overdue
FROM paths p CROSS JOIN LATERAL (
  SELECT count(*)::int AS assigned, count(e.completed_at)::int AS completed,
    (count(*) FILTER (WHERE e.completed_at IS NULL AND e.due_at < now()))::int AS overdue
  FROM path_enrollments e WHERE e.path_id = p.id
) r
WHERE p.branch_id = @branch_id AND p.id > @after_id
  AND (sqlc.narg('owner_id')::bigint IS NULL OR p.owner_id = sqlc.narg('owner_id'))
ORDER BY p.id LIMIT @max_rows;
