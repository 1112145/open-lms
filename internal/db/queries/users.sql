-- name: UserByEmail :one
SELECT * FROM users WHERE email = @email;

-- name: UserInBranch :one
SELECT * FROM users WHERE id = @id AND branch_id = @branch_id;

-- name: ListUsers :many
SELECT * FROM users WHERE branch_id = @branch_id AND id > @after_id ORDER BY id LIMIT @max_rows;

-- name: CreateUser :one
INSERT INTO users (branch_id, email, name, role, locale, password_hash)
VALUES (@branch_id, @email, @name, @role, @locale, sqlc.narg('password_hash'))
RETURNING *;

-- name: UpdateUser :one
UPDATE users SET name = @name, role = @role,
  disabled_at = CASE WHEN @disabled::boolean THEN coalesce(disabled_at, now()) END
WHERE id = @id AND branch_id = @branch_id
RETURNING *;

-- name: SetLocale :exec
UPDATE users SET locale = @locale WHERE id = @id;

-- name: SetPassword :exec
UPDATE users SET password_hash = @password_hash WHERE id = @id;

-- name: LockActiveAdmins :many
-- Locks the rows so that two administrators cannot demote each other at the same time.
SELECT id FROM users
WHERE branch_id = @branch_id AND role = 'admin' AND disabled_at IS NULL
ORDER BY id FOR UPDATE;

-- name: MainBranchID :one
SELECT id FROM branches WHERE slug = 'main';

-- name: SearchUsers :many
SELECT * FROM users
WHERE branch_id = @branch_id AND search LIKE '%' || search_text(@query::text) || '%' AND id > @after_id
ORDER BY id LIMIT @max_rows;

-- name: ActiveUserNames :many
-- Only of the users of this branch who can still sign in.
SELECT name FROM users WHERE id = ANY(@ids::bigint[]) AND branch_id = @branch_id AND disabled_at IS NULL ORDER BY name;
