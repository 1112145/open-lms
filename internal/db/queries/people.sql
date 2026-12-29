-- name: ListGroups :many
SELECT g.id, g.name, (SELECT count(*) FROM group_members m WHERE m.group_id = g.id)::int AS members,
  ARRAY(SELECT u.name FROM group_members m JOIN users u ON u.id = m.user_id
    WHERE m.group_id = g.id ORDER BY m.user_id LIMIT 3)::text[] AS first_members
FROM groups g WHERE g.branch_id = @branch_id ORDER BY g.name;

-- name: SearchGroups :many
SELECT g.id, g.name, (SELECT count(*) FROM group_members m WHERE m.group_id = g.id)::int AS members
FROM groups g WHERE g.branch_id = @branch_id AND g.search LIKE '%' || search_text(@query::text) || '%'
ORDER BY g.name LIMIT @max_rows;

-- name: GroupInBranch :one
SELECT id, name FROM groups WHERE id = @id AND branch_id = @branch_id;

-- name: LockGroup :one
-- Assigning a course and adding a member both lock the group. Otherwise someone who joins at
-- the moment a course is assigned could miss it.
SELECT name FROM groups WHERE id = @id AND branch_id = @branch_id FOR NO KEY UPDATE;

-- name: CreateGroup :one
INSERT INTO groups (branch_id, name) VALUES (@branch_id, @name) RETURNING id, name;

-- name: RenameGroup :execrows
UPDATE groups SET name = @name WHERE id = @id AND branch_id = @branch_id;

-- name: DeleteGroup :execrows
DELETE FROM groups WHERE id = @id AND branch_id = @branch_id;

-- name: ListGroupMembers :many
SELECT u.id, u.name, u.email FROM group_members m JOIN users u ON u.id = m.user_id
WHERE m.group_id = @group_id AND u.id > @after_id ORDER BY u.id LIMIT @max_rows;

-- name: ListGroupCourses :many
SELECT c.id, c.title, g.due_at FROM group_courses g JOIN courses c ON c.id = g.course_id
WHERE g.group_id = @group_id ORDER BY c.title;

-- name: AddGroupMembers :many
-- Returns only the people who were not in the group yet.
INSERT INTO group_members (group_id, user_id) SELECT @group_id, unnest(@user_ids::bigint[])
ON CONFLICT DO NOTHING RETURNING user_id;

-- name: RemoveGroupMember :execrows
DELETE FROM group_members WHERE group_id = @group_id AND user_id = @user_id;

-- name: GroupMemberIDs :many
SELECT user_id FROM group_members WHERE group_id = @group_id;

-- name: SetGroupCourse :exec
INSERT INTO group_courses (group_id, course_id, due_at) VALUES (@group_id, @course_id, sqlc.narg('due_at'))
ON CONFLICT (group_id, course_id) DO UPDATE SET due_at = excluded.due_at;

-- name: RemoveGroupCourse :execrows
DELETE FROM group_courses WHERE group_id = @group_id AND course_id = @course_id;

-- name: CourseTitle :one
SELECT title FROM courses WHERE id = @id;

-- name: Enroll :many
-- Gives the course to those of these people who do not have it, and returns them. It is due
-- together with the path or the course that it is needed for, unless that day is over. Progress
-- from an earlier assignment counts again.
WITH added AS (
  INSERT INTO enrollments (user_id, course_id, path_id, due_at, lessons_done, completed_at, handed_in)
  SELECT u.id, c.id, p.path_id,
    coalesce(CASE WHEN p.due_at > now() THEN p.due_at END, CASE WHEN n.due_at > now() THEN n.due_at END, sqlc.narg('due_at')::timestamptz) AS due_at,
    d.done, CASE WHEN c.published_lesson_count > 0 AND d.done >= c.published_lesson_count THEN d.last END AS completed_at,
    EXISTS (SELECT FROM submissions s WHERE s.user_id = u.id AND s.course_id = c.id AND s.waiting) AS handed_in
  FROM unnest(@user_ids::bigint[]) AS u(id) CROSS JOIN courses c
  LEFT JOIN path_enrollments p ON p.user_id = u.id AND p.path_id = sqlc.narg('path_id')::bigint
  LEFT JOIN enrollments n ON n.user_id = u.id AND n.course_id = sqlc.narg('needed_by')::bigint
  CROSS JOIN LATERAL (
    SELECT count(*)::int AS done, max(p.completed_at) AS last
    FROM lesson_progress p JOIN published_lessons l ON l.course_id = p.course_id AND l.lesson_id = p.lesson_id
    WHERE p.user_id = u.id AND p.course_id = c.id
  ) d
  WHERE c.id = @course_id
  ON CONFLICT (user_id, course_id) DO NOTHING RETURNING user_id, completed_at
)
SELECT a.user_id, u.name, (a.completed_at IS NOT NULL)::boolean AS completed
FROM added a JOIN users u ON u.id = a.user_id ORDER BY a.user_id;

-- name: SetDueDate :exec
-- The course no longer depends on the path that gave it to them.
UPDATE enrollments SET due_at = sqlc.narg('due_at'), path_id = NULL
WHERE course_id = @course_id AND user_id = ANY(@user_ids::bigint[]);

-- name: Unenroll :execrows
DELETE FROM enrollments WHERE user_id = @user_id AND course_id = @course_id;

-- name: ListLearners :many
SELECT u.id, u.name, u.email, e.lessons_done, e.assigned_at, e.due_at, e.completed_at, e.handed_in,
  coalesce((SELECT x.code FROM certificates x WHERE x.user_id = e.user_id AND x.course_id = e.course_id
    AND e.completed_at IS NOT NULL ORDER BY x.issued_at DESC LIMIT 1), '')::text AS certificate
FROM enrollments e JOIN users u ON u.id = e.user_id
WHERE e.course_id = @course_id AND e.user_id > @after_id ORDER BY e.user_id LIMIT @max_rows;

-- name: AssignmentEmail :one
SELECT u.name, u.email, u.locale, b.domain, c.id AS course_id, c.published_title AS title, e.due_at, r.expires_at AS renew_before
FROM enrollments e JOIN users u ON u.id = e.user_id JOIN courses c ON c.id = e.course_id JOIN branches b ON b.id = u.branch_id
LEFT JOIN certificates r ON r.user_id = e.user_id AND r.course_id = e.course_id AND r.renewed_at = e.assigned_at
WHERE e.user_id = @user_id AND e.course_id = @course_id
  AND u.disabled_at IS NULL AND e.completed_at IS NULL AND c.published_at IS NOT NULL;
