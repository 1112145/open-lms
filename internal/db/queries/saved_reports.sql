-- name: SavedReports :many
-- With an owner, only the reports of this person.
SELECT sqlc.embed(r), sqlc.embed(o), coalesce(c.published_title, '') AS course, coalesce(p.name, '') AS path,
  coalesce(g.name, '') AS group_name, coalesce(m.name, '') AS manager
FROM reports r JOIN users o ON o.id = r.owner_id LEFT JOIN courses c ON c.id = r.course_id
LEFT JOIN paths p ON p.id = r.path_id LEFT JOIN groups g ON g.id = r.group_id LEFT JOIN users m ON m.id = r.manager_id
WHERE r.branch_id = @branch_id AND (sqlc.narg('owner_id')::bigint IS NULL OR r.owner_id = sqlc.narg('owner_id'))
  AND (sqlc.narg('id')::bigint IS NULL OR r.id = sqlc.narg('id'))
ORDER BY r.name, r.id;

-- name: CountReports :one
SELECT count(*) FROM reports WHERE branch_id = @branch_id;

-- name: CreateReport :one
-- UpdateReport fills it in.
INSERT INTO reports (branch_id, owner_id, name, content, status, format, every, on_day, recipient_ids)
VALUES (@branch_id, @owner_id, '', 'progress', '', 'xlsx', 'never', 0, '{}') RETURNING id;

-- name: UpdateReport :exec
-- The day of the next email only changes together with the schedule.
UPDATE reports SET name = @name, content = @content, course_id = sqlc.narg('course_id'), path_id = sqlc.narg('path_id'),
  group_id = sqlc.narg('group_id'), manager_id = sqlc.narg('manager_id'), status = @status, days = sqlc.narg('days'),
  format = @format, every = @every, on_day = @on_day, recipient_ids = @recipient_ids,
  next_on = CASE WHEN every = @every AND on_day = @on_day THEN next_on ELSE sqlc.narg('next_on') END
WHERE id = @id;

-- name: DeleteReport :exec
DELETE FROM reports WHERE id = @id;

-- name: DueReports :many
SELECT sqlc.embed(r), sqlc.embed(o) FROM reports r JOIN users o ON o.id = r.owner_id
WHERE r.next_on <= @today ORDER BY r.id FOR UPDATE OF r SKIP LOCKED;

-- name: SetReportDate :exec
UPDATE reports SET next_on = @next_on WHERE id = @id;

-- name: ActivePeople :many
SELECT id, name, email FROM users WHERE branch_id = @branch_id AND id = ANY(@ids::bigint[]) AND disabled_at IS NULL;
