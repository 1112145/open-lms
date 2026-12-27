-- name: MyAnnouncements :many
-- What the first page shows to someone.
SELECT a.id, a.title, a.body, a.created_at FROM announcements a
WHERE a.branch_id = @branch_id AND a.ends_at > now()
  AND (a.group_ids = '{}' OR EXISTS (SELECT FROM group_members m WHERE m.user_id = @user_id AND m.group_id = ANY(a.group_ids)))
  AND NOT EXISTS (SELECT FROM closed_announcements c WHERE c.user_id = @user_id AND c.announcement_id = a.id)
ORDER BY a.id DESC LIMIT 20;

-- name: CloseAnnouncement :exec
INSERT INTO closed_announcements (user_id, announcement_id)
SELECT @user_id, a.id FROM announcements a WHERE a.id = @id AND a.branch_id = @branch_id ON CONFLICT DO NOTHING;

-- name: ListAnnouncements :many
-- All of them, or only those for one user.
SELECT * FROM announcements a WHERE a.branch_id = @branch_id AND a.id < @before_id
  AND (sqlc.narg('user_id')::bigint IS NULL OR a.group_ids = '{}'
    OR EXISTS (SELECT FROM group_members m WHERE m.user_id = sqlc.narg('user_id')::bigint AND m.group_id = ANY(a.group_ids)))
ORDER BY a.id DESC LIMIT @max_rows;

-- name: Announcement :one
SELECT * FROM announcements WHERE id = @id AND branch_id = @branch_id;

-- name: CreateAnnouncement :one
INSERT INTO announcements (branch_id, title, body, group_ids, ends_at) VALUES (@branch_id, @title, @body, @group_ids, @ends_at)
RETURNING *;

-- name: UpdateAnnouncement :one
UPDATE announcements SET title = @title, body = @body, group_ids = @group_ids, ends_at = @ends_at
WHERE id = @id AND branch_id = @branch_id RETURNING *;

-- name: DeleteAnnouncement :one
DELETE FROM announcements WHERE id = @id AND branch_id = @branch_id RETURNING title;

-- name: GroupsByID :many
SELECT id, name FROM groups WHERE branch_id = @branch_id AND id = ANY(@ids::bigint[]) ORDER BY name;

-- name: AnnouncementReaders :many
SELECT u.id FROM announcements a JOIN users u ON u.branch_id = a.branch_id
WHERE a.id = @id AND u.disabled_at IS NULL
  AND (a.group_ids = '{}' OR EXISTS (SELECT FROM group_members m WHERE m.user_id = u.id AND m.group_id = ANY(a.group_ids)))
ORDER BY u.id;

-- name: AnnouncementEmail :one
SELECT a.title, a.body, u.email, u.name, u.locale, b.domain
FROM announcements a JOIN users u ON u.branch_id = a.branch_id JOIN branches b ON b.id = a.branch_id
WHERE a.id = @id AND u.id = @user_id AND u.disabled_at IS NULL;
