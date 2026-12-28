-- name: PairReader :exec
INSERT INTO readers(user_id,session_hash,token_hash) VALUES (@user_id,@session_hash,@token_hash)
ON CONFLICT(user_id) DO UPDATE SET session_hash=excluded.session_hash,token_hash=excluded.token_hash;

-- name: UnpairReader :exec
DELETE FROM readers WHERE user_id=@user_id;

-- name: Reader :one
SELECT sqlc.embed(u) FROM readers d JOIN users u ON u.id=d.user_id
 JOIN sessions s ON s.user_id=d.user_id AND s.token_hash=d.session_hash
WHERE d.token_hash=@token_hash AND s.expires_at>now() AND u.disabled_at IS NULL AND u.branch_id=@branch_id;

-- name: OfflinePage :one
SELECT p.body,p.title,e.assigned_at,c.published_at FROM enrollments e JOIN courses c ON c.id=e.course_id
JOIN published_lessons p ON p.course_id=c.id
WHERE e.course_id=@course_id AND e.user_id=@user_id AND p.lesson_id=@lesson_id AND p.kind='page'
 AND c.published_at IS NOT NULL;
