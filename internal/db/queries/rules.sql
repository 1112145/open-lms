-- name: ListRules :many
SELECT r.id, coalesce(r.on_group_id, r.on_course_id, r.on_path_id, 0)::bigint AS on_id, coalesce(g.name, c.published_title, p.name, '')::text AS on_name,
  CASE WHEN r.on_group_id IS NOT NULL THEN 'group' WHEN r.on_course_id IS NOT NULL THEN 'course' WHEN r.on_path_id IS NOT NULL THEN 'path' ELSE 'account' END AS on_type,
  coalesce(r.course_id, r.path_id, r.group_id)::bigint AS give_id, coalesce(gc.published_title, gp.name, gg.name)::text AS give_name,
  CASE WHEN r.course_id IS NOT NULL THEN 'course' WHEN r.path_id IS NOT NULL THEN 'path' ELSE 'group' END AS give_type
FROM rules r
LEFT JOIN groups g ON g.id = r.on_group_id LEFT JOIN courses c ON c.id = r.on_course_id LEFT JOIN paths p ON p.id = r.on_path_id
LEFT JOIN courses gc ON gc.id = r.course_id LEFT JOIN paths gp ON gp.id = r.path_id LEFT JOIN groups gg ON gg.id = r.group_id
WHERE r.branch_id = @branch_id AND (sqlc.narg('id')::bigint IS NULL OR r.id = sqlc.narg('id')) ORDER BY r.id;

-- name: CreateRule :one
-- Returns nothing when the same rule exists.
INSERT INTO rules (branch_id, on_group_id, on_course_id, on_path_id, course_id, path_id, group_id)
VALUES (@branch_id, @on_group_id, @on_course_id, @on_path_id, @course_id, @path_id, @group_id)
ON CONFLICT DO NOTHING RETURNING id;

-- name: DeleteRule :exec
DELETE FROM rules WHERE id = @id;

-- name: RulesFor :many
-- What people in the branch of this user get when they join the group or complete the course or
-- path, or without any of them, when they get an account.
SELECT r.branch_id, r.course_id, r.path_id, r.group_id, coalesce(c.published_title, p.name, g.name)::text AS name
FROM rules r LEFT JOIN courses c ON c.id = r.course_id LEFT JOIN paths p ON p.id = r.path_id LEFT JOIN groups g ON g.id = r.group_id
WHERE r.branch_id = (SELECT u.branch_id FROM users u WHERE u.id = @user_id)
  AND r.on_group_id IS NOT DISTINCT FROM sqlc.narg('on_group_id')
  AND r.on_course_id IS NOT DISTINCT FROM sqlc.narg('on_course_id')
  AND r.on_path_id IS NOT DISTINCT FROM sqlc.narg('on_path_id')
ORDER BY r.id;

-- name: UserNames :many
SELECT name FROM users WHERE id = ANY(@ids::bigint[]) ORDER BY name;
