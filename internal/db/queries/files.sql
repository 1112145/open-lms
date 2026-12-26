-- name: CreateFile :one
INSERT INTO files (branch_id, uploaded_by, name, content_type, size)
VALUES (@branch_id, @uploaded_by, @name, @content_type, @size) RETURNING *;

-- name: FileInBranch :one
SELECT * FROM files WHERE id = @id AND branch_id = @branch_id;

-- name: SetFileReady :exec
UPDATE files SET ready = true WHERE id = @id;

-- name: UnfinishedFiles :many
SELECT id FROM files WHERE NOT ready AND created_at < now() - interval '1 day' ORDER BY created_at LIMIT 1000;

-- name: DeleteUnfinishedFile :exec
DELETE FROM files WHERE id = @id AND NOT ready;
