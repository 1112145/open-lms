-- name: CreateFile :one
INSERT INTO files (branch_id, uploaded_by, name, content_type, size, course_id)
VALUES (@branch_id, @uploaded_by, @name, @content_type, @size, sqlc.narg('course_id')) RETURNING *;

-- name: FileInBranch :one
-- A file that everybody in the branch may open.
SELECT * FROM files WHERE id = @id AND branch_id = @branch_id AND course_id IS NULL;

-- name: AnyFileInBranch :one
-- Also finds what learners hand in, which only some people may open.
SELECT * FROM files WHERE id = @id AND branch_id = @branch_id;

-- name: SetFileReady :one
UPDATE files SET ready = true, view = sqlc.narg('view') WHERE id = @id RETURNING *;

-- name: SetFileView :exec
UPDATE files SET view = @view::text WHERE id = @id;

-- name: WaitingFile :one
SELECT * FROM files WHERE id = @id AND view = 'waiting' AND ready;

-- name: WaitingFiles :many
-- Files that pages cannot show yet. What learners upload counts once it has been handed in.
SELECT * FROM files WHERE view = 'waiting' AND ready AND (course_id IS NULL OR submission_id IS NOT NULL)
  AND CASE WHEN content_type LIKE 'video/%' THEN @videos::boolean ELSE @documents::boolean END
ORDER BY created_at LIMIT 1000;

-- name: CountUnusedFiles :one
-- What someone has uploaded for an assignment and not handed in.
SELECT count(*) FROM files WHERE uploaded_by = @user_id AND course_id IS NOT NULL AND submission_id IS NULL;

-- name: TakeUnusedFiles :many
-- Uploads that were never finished, and files that were never handed in. Nobody can hand them in
-- any more after this.
UPDATE files f SET ready = false FROM (
  SELECT x.id FROM files x
  WHERE (NOT x.ready OR (x.course_id IS NOT NULL AND x.submission_id IS NULL)) AND x.created_at < now() - interval '1 day'
  ORDER BY x.created_at LIMIT 1000 FOR UPDATE SKIP LOCKED
) old WHERE f.id = old.id RETURNING f.id;

-- name: DeleteUnfinishedFile :exec
DELETE FROM files WHERE id = @id AND NOT ready;
