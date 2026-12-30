-- name: Authored :exec
INSERT INTO authored_courses(course_id,source_id,locale) VALUES (@course_id,sqlc.narg('source_id'),@locale);

-- name: AskForReview :exec
-- What an assistant changes has to be checked, also in a course that people wrote.
INSERT INTO authored_courses (course_id, locale) VALUES (@course_id, @locale)
ON CONFLICT (course_id) DO UPDATE SET reviewed_by = NULL, reviewed_at = NULL;

-- name: ReviewDraft :execrows
UPDATE authored_courses SET reviewed_by=@reviewer::bigint,reviewed_at=now()
WHERE course_id=@course_id AND reviewed_at IS NULL;

-- name: NeedsReview :one
SELECT EXISTS(SELECT FROM authored_courses WHERE course_id=@course_id AND reviewed_at IS NULL);

-- name: Translations :many
SELECT c.id,c.title FROM courses c JOIN authored_courses a ON
  ((a.source_id=@course_id::bigint AND c.id=a.course_id) OR (a.course_id=@course_id AND c.id=a.source_id))
WHERE c.branch_id=@branch_id AND (c.owner_id=@viewer OR @all_courses::boolean) ORDER BY c.id;

-- name: DraftContent :many
SELECT * FROM lessons WHERE course_id=@course_id ORDER BY position;
