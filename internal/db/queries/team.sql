-- name: Me :one
-- What the menu needs to know about the signed-in user.
SELECT EXISTS (SELECT FROM users r WHERE r.manager_id = @user_id::bigint) AS has_team,
  EXISTS (SELECT FROM certificates c WHERE c.user_id = @user_id::bigint) AS has_certificates;

-- name: ReportsTo :one
-- Whether someone reports to this manager, directly or through others. UNION drops rows that
-- were already found, so the walk always ends.
WITH RECURSIVE above AS (
  SELECT u.manager_id FROM users u WHERE u.id = @user_id
  UNION
  SELECT u.manager_id FROM above a JOIN users u ON u.id = a.manager_id
)
SELECT EXISTS (SELECT FROM above WHERE above.manager_id = @manager_id::bigint);

-- name: TeamIDs :many
-- Everyone who reports to this manager, directly or through others.
WITH RECURSIVE team AS (
  SELECT u.id FROM users u WHERE u.manager_id = @manager_id::bigint
  UNION
  SELECT u.id FROM team t JOIN users u ON u.manager_id = t.id
)
SELECT team.id FROM team;

-- name: TeamReport :many
-- The people who report directly to this manager. Someone who can no longer sign in stays in
-- the list while others still report to them.
SELECT u.id, u.name, u.email, (u.disabled_at IS NOT NULL)::boolean AS disabled, t.reports, r.assigned, r.completed, r.overdue
FROM users u CROSS JOIN LATERAL (
  SELECT count(*)::int AS reports FROM users x WHERE x.manager_id = u.id
) t CROSS JOIN LATERAL (
  SELECT count(*)::int AS assigned, count(e.completed_at)::int AS completed,
    (count(*) FILTER (WHERE e.completed_at IS NULL AND e.due_at < now() AND NOT e.handed_in))::int AS overdue
  FROM enrollments e WHERE e.user_id = u.id
) r
WHERE u.manager_id = @manager_id::bigint AND (u.disabled_at IS NULL OR t.reports > 0) AND u.id > @after_id
ORDER BY u.id LIMIT @max_rows;

-- name: Managers :many
SELECT id, email, manager_id, disabled_at FROM users WHERE branch_id = @branch_id;

-- name: SetManagers :many
-- Returns the names of the people whose manager changed.
UPDATE users u SET manager_id = m.id
FROM (SELECT unnest(@emails::text[]) AS email, unnest(@managers::text[]) AS manager) f JOIN users m ON m.email = f.manager
WHERE u.email = f.email AND u.branch_id = @branch_id AND m.branch_id = @branch_id AND u.manager_id IS DISTINCT FROM m.id
RETURNING u.name;
