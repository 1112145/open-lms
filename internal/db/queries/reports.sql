-- name: LogEvent :exec
INSERT INTO events (branch_id, actor_id, actor_name, action, target_name, details)
VALUES (@branch_id, @actor_id, @actor_name, @action, @target_name, @details);

-- name: LogCompletion :exec
INSERT INTO events (branch_id, actor_id, actor_name, action, target_name)
SELECT u.branch_id, u.id, u.name, 'course.completed', c.published_title
FROM users u, courses c WHERE u.id = @user_id AND c.id = @course_id;

-- name: ListEvents :many
SELECT id, created_at, actor_name, action, target_name, details FROM events
WHERE branch_id = @branch_id AND id < @before_id ORDER BY id DESC LIMIT @max_rows;

-- name: CourseReport :many
SELECT c.id, c.published_title AS name, r.assigned, r.completed, r.overdue
FROM courses c CROSS JOIN LATERAL (
  SELECT count(*)::int AS assigned, count(e.completed_at)::int AS completed,
    (count(*) FILTER (WHERE e.completed_at IS NULL AND e.due_at < now() AND NOT e.handed_in))::int AS overdue
  FROM enrollments e WHERE e.course_id = c.id
) r
WHERE c.branch_id = @branch_id AND c.published_at IS NOT NULL AND c.id > @after_id
  AND (sqlc.narg('owner_id')::bigint IS NULL OR c.owner_id = sqlc.narg('owner_id'))
ORDER BY c.id LIMIT @max_rows;

-- name: PeopleReport :many
SELECT u.id, u.name, u.email, r.assigned, r.completed, r.overdue
FROM users u CROSS JOIN LATERAL (
  SELECT count(*)::int AS assigned, count(e.completed_at)::int AS completed,
    (count(*) FILTER (WHERE e.completed_at IS NULL AND e.due_at < now() AND NOT e.handed_in))::int AS overdue
  FROM enrollments e WHERE e.user_id = u.id
) r
WHERE u.branch_id = @branch_id AND u.id > @after_id ORDER BY u.id LIMIT @max_rows;

-- name: GroupReport :many
SELECT g.id, g.name, r.assigned, r.completed, r.overdue
FROM groups g CROSS JOIN LATERAL (
  SELECT count(*)::int AS assigned, count(e.completed_at)::int AS completed,
    (count(*) FILTER (WHERE e.completed_at IS NULL AND e.due_at < now() AND NOT e.handed_in))::int AS overdue
  FROM group_members m JOIN enrollments e ON e.user_id = m.user_id WHERE m.group_id = g.id
) r
WHERE g.branch_id = @branch_id AND g.id > @after_id ORDER BY g.id LIMIT @max_rows;

-- name: ExportEnrollments :many
-- One batch of a report, which continues after the last user and course of the previous batch.
SELECT u.id AS user_id, c.id AS course_id, u.name, u.email, c.published_title AS course,
  c.published_lesson_count AS lesson_count, e.lessons_done, e.assigned_at, e.due_at, e.completed_at, e.handed_in
FROM enrollments e JOIN users u ON u.id = e.user_id JOIN courses c ON c.id = e.course_id
WHERE u.branch_id = @branch_id AND (e.user_id, e.course_id) > (@after_user::bigint, @after_course::bigint)
  AND (sqlc.narg('owner_id')::bigint IS NULL OR c.owner_id = sqlc.narg('owner_id'))
  AND (sqlc.narg('course_id')::bigint IS NULL OR e.course_id = sqlc.narg('course_id'))
  AND (sqlc.narg('user_id')::bigint IS NULL OR e.user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('user_ids')::bigint[] IS NULL OR e.user_id = ANY(sqlc.narg('user_ids')))
  AND (sqlc.narg('group_id')::bigint IS NULL OR e.user_id IN (SELECT m.user_id FROM group_members m WHERE m.group_id = sqlc.narg('group_id')))
  AND (u.disabled_at IS NULL OR NOT @active_only::boolean)
  AND (sqlc.narg('completed_since')::timestamptz IS NULL OR e.completed_at >= sqlc.narg('completed_since'))
  AND CASE @status::text WHEN 'completed' THEN e.completed_at IS NOT NULL WHEN 'open' THEN e.completed_at IS NULL
    WHEN 'overdue' THEN e.completed_at IS NULL AND e.due_at < now() AND NOT e.handed_in ELSE true END
  AND (sqlc.narg('path_id')::bigint IS NULL OR (
    e.user_id IN (SELECT p.user_id FROM path_enrollments p WHERE p.path_id = sqlc.narg('path_id'))
    AND e.course_id IN (SELECT k.course_id FROM path_courses k WHERE k.path_id = sqlc.narg('path_id'))))
ORDER BY e.user_id, e.course_id LIMIT @max_rows;

-- name: ExportCertificates :many
-- One batch of the latest certificates that active people have for each course.
SELECT x.user_id, x.course_id, u.name, u.email, x.title AS course, x.code, x.issued_at, x.expires_at
FROM certificates x JOIN users u ON u.id = x.user_id JOIN courses c ON c.id = x.course_id
WHERE u.branch_id = @branch_id AND u.disabled_at IS NULL AND (x.user_id, x.course_id) > (@after_user::bigint, @after_course::bigint)
  AND NOT EXISTS (SELECT FROM certificates y WHERE y.user_id = x.user_id AND y.course_id = x.course_id AND y.issued_at > x.issued_at)
  AND (sqlc.narg('owner_id')::bigint IS NULL OR c.owner_id = sqlc.narg('owner_id'))
  AND (sqlc.narg('course_id')::bigint IS NULL OR x.course_id = sqlc.narg('course_id'))
  AND (sqlc.narg('path_id')::bigint IS NULL OR (
    x.user_id IN (SELECT p.user_id FROM path_enrollments p WHERE p.path_id = sqlc.narg('path_id'))
    AND x.course_id IN (SELECT k.course_id FROM path_courses k WHERE k.path_id = sqlc.narg('path_id'))))
  AND (sqlc.narg('user_ids')::bigint[] IS NULL OR x.user_id = ANY(sqlc.narg('user_ids')))
  AND (sqlc.narg('group_id')::bigint IS NULL OR x.user_id IN (SELECT m.user_id FROM group_members m WHERE m.group_id = sqlc.narg('group_id')))
  AND CASE @status::text WHEN 'valid' THEN x.expires_at IS NULL OR x.expires_at > now() WHEN 'expired' THEN x.expires_at <= now()
    WHEN 'expiring' THEN x.expires_at < @expires_before::timestamptz ELSE true END
ORDER BY x.user_id, x.course_id LIMIT @max_rows;

-- name: ExportUsers :many
SELECT u.id, u.name, u.email, u.role, u.locale, u.disabled_at, coalesce(g.names, '')::text AS groups, coalesce(b.email, '') AS manager
FROM users u LEFT JOIN users b ON b.id = u.manager_id LEFT JOIN LATERAL (
  SELECT string_agg(g.name, '; ' ORDER BY g.name) AS names
  FROM group_members m JOIN groups g ON g.id = m.group_id WHERE m.user_id = u.id
) g ON true
WHERE u.branch_id = @branch_id AND u.id > @after_id ORDER BY u.id LIMIT @max_rows;

-- name: ExistingUsers :many
SELECT email, branch_id FROM users WHERE email = ANY(@emails::text[]);

-- name: CreateUsers :many
INSERT INTO users (branch_id, email, name, role, locale)
SELECT @branch_id, unnest(@emails::text[]), unnest(@names::text[]), unnest(@roles::text[]), unnest(@locales::text[])
RETURNING id, email;

-- name: EnsureGroup :one
INSERT INTO groups (branch_id, name) VALUES (@branch_id, @name)
ON CONFLICT (branch_id, name) DO UPDATE SET name = excluded.name RETURNING id;

-- name: Branding :one
SELECT display_name, color, logo_id, domain FROM branches WHERE id = @id;

-- name: Domain :one
SELECT domain FROM branches WHERE id = @id;

-- name: SiteBranding :one
SELECT b.slug, b.display_name, b.color, b.domain, f.id AS logo_id, b.signup_open, b.signup_domains, b.assistants,
  (b.assistants <> '{}' OR EXISTS (SELECT FROM apps a WHERE a.branch_id = b.id))::boolean AS assistants_open FROM branches b
LEFT JOIN files f ON f.id = b.logo_id AND f.ready WHERE b.id = @id;

-- name: SetBranding :exec
UPDATE branches SET display_name = @display_name, color = @color, logo_id = sqlc.narg('logo_id'), domain = @domain WHERE id = @id;

-- name: SiteLogo :one
SELECT f.* FROM branches b JOIN files f ON f.id = b.logo_id WHERE b.id = @id AND f.ready;

-- name: AnalyticsTotals :one
SELECT count(*)::int AS assigned, count(e.completed_at)::int AS completed,
       count(*) FILTER (WHERE e.completed_at IS NULL AND e.due_at < now() AND NOT e.handed_in)::int AS overdue
FROM courses c JOIN enrollments e ON e.course_id = c.id
WHERE c.branch_id = @branch_id AND c.published_at IS NOT NULL;

-- name: AnalyticsDays :many
SELECT to_char(created_at AT TIME ZONE @zone::text, 'YYYY-MM-DD')::text AS day,
       count(*) FILTER (WHERE action = 'user.signed_in')::int AS logins,
       count(*) FILTER (WHERE action = 'course.completed')::int AS completions
FROM events WHERE branch_id = @branch_id AND created_at >= @since::timestamptz
GROUP BY 1 ORDER BY 1;
