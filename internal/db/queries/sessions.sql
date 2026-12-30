-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (@token_hash, @user_id, @expires_at);

-- name: UserBySession :one
SELECT sqlc.embed(u) FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.token_hash = @token_hash AND s.expires_at > now() AND u.disabled_at IS NULL
  AND u.branch_id = coalesce(
    (SELECT id FROM branches WHERE domain <> '' AND domain = @host::text),
    (SELECT id FROM branches WHERE slug = 'main'));

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = @token_hash;

-- name: DeleteUserSessions :exec
-- Signs a person out everywhere, and disconnects their AI assistants.
WITH assistants AS (DELETE FROM connections WHERE connections.user_id = @user_id)
DELETE FROM sessions WHERE sessions.user_id = @user_id;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at < now();

-- name: CreatePasswordToken :exec
INSERT INTO password_tokens (token_hash, user_id, expires_at) VALUES (@token_hash, @user_id, @expires_at);

-- name: UsePasswordToken :one
DELETE FROM password_tokens t USING users u
WHERE t.token_hash = @token_hash AND t.expires_at > now() AND u.id = t.user_id AND u.disabled_at IS NULL AND u.branch_id = @branch_id
RETURNING t.user_id;

-- name: DeleteUserPasswordTokens :exec
DELETE FROM password_tokens WHERE user_id = @user_id;

-- name: DeleteExpiredPasswordTokens :exec
DELETE FROM password_tokens WHERE expires_at < now();
