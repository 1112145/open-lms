-- name: AddKey :one
INSERT INTO api_keys (owner_id,name,token_hash,scopes) VALUES (@owner_id,@name,@token_hash,@scopes) RETURNING id;

-- name: Keys :many
SELECT k.id,k.name,k.scopes,k.created_at,u.name AS owner FROM api_keys k JOIN users u ON u.id=k.owner_id
WHERE u.branch_id=@branch_id ORDER BY k.id DESC;

-- name: DeleteKey :one
DELETE FROM api_keys k USING users u WHERE k.owner_id=u.id AND u.branch_id=@branch_id AND k.id=@id RETURNING k.name;

-- name: KeyOwner :one
SELECT sqlc.embed(u), k.scopes FROM api_keys k JOIN users u ON u.id=k.owner_id
WHERE k.token_hash=@token_hash AND u.branch_id=@branch_id AND u.disabled_at IS NULL AND u.role='admin';

-- name: DirectoryUsers :many
SELECT id,name,email,disabled_at,external_id FROM users WHERE branch_id=@branch_id
  AND (@email::text = '' OR email=@email) AND (@external::text = '' OR external_id=@external)
ORDER BY id LIMIT @max_rows OFFSET @skip_rows;

-- name: DirectoryCount :one
SELECT count(*)::int FROM users WHERE branch_id=@branch_id
  AND (@email::text = '' OR email=@email) AND (@external::text = '' OR external_id=@external);

-- name: SyncUser :one
UPDATE users SET name=@name, email=@email, external_id=sqlc.narg('external_id'),
  disabled_at=CASE WHEN @disabled::boolean THEN coalesce(disabled_at,now()) END
WHERE id=@id AND branch_id=@branch_id AND role='learner' AND custom_role_id IS NULL RETURNING *;

-- name: Subscribe :exec
INSERT INTO webhook_targets(branch_id) VALUES (@branch_id) ON CONFLICT DO NOTHING;

-- name: ClaimWebhook :one
-- Lease before doing I/O. If a worker crashes the event becomes available again.
UPDATE webhook_outbox d SET attempts=d.attempts+1,
  available_at=now()+make_interval(secs => least(3600,30*(1 << d.attempts)))
FROM events e WHERE d.event_id=e.id AND e.id=(
  SELECT w.event_id FROM webhook_outbox w WHERE w.branch_id=@branch_id AND w.attempts<12 AND w.available_at<=now()
  ORDER BY w.available_at,w.event_id LIMIT 1 FOR UPDATE SKIP LOCKED
) RETURNING e.id,e.action,e.actor_id,e.target_name,e.created_at;

-- name: FinishWebhook :exec
DELETE FROM webhook_outbox WHERE event_id=@event_id;

-- name: RevokeOwnerKeys :exec
DELETE FROM api_keys WHERE owner_id=@owner_id;
