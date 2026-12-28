-- name: UserByEmail :one
SELECT * FROM users WHERE email = @email;

-- name: UserInBranch :one
SELECT * FROM users WHERE id = @id AND branch_id = @branch_id;

-- name: ListUsers :many
SELECT sqlc.embed(u), coalesce(m.name, '') AS manager_name FROM users u LEFT JOIN users m ON m.id = u.manager_id
WHERE u.branch_id = @branch_id AND u.id > @after_id ORDER BY u.id LIMIT @max_rows;

-- name: CreateUser :one
INSERT INTO users (branch_id, email, name, role, locale, password_hash, manager_id)
VALUES (@branch_id, @email, @name, @role, @locale, sqlc.narg('password_hash'), sqlc.narg('manager_id'))
RETURNING *;

-- name: UpdateUser :one
UPDATE users SET name = @name, role = @role, manager_id = sqlc.narg('manager_id'),
  disabled_at = CASE WHEN @disabled::boolean THEN coalesce(disabled_at, now()) END
WHERE id = @id AND branch_id = @branch_id
RETURNING *;

-- name: SetLocale :exec
UPDATE users SET locale = @locale WHERE id = @id;

-- name: SetPassword :exec
UPDATE users SET password_hash = @password_hash WHERE id = @id;

-- name: LockActiveAdmins :many
-- Locks the rows so that two administrators cannot demote each other at the same time. Everything
-- that changes managers takes this lock too, so that two changes cannot form a circle.
SELECT id FROM users
WHERE branch_id = @branch_id AND role = 'admin' AND disabled_at IS NULL
ORDER BY id FOR UPDATE;

-- name: UserBySSO :one
SELECT * FROM users WHERE sso_issuer = @issuer AND sso_subject = @subject;

-- name: LinkSSO :one
UPDATE users SET sso_issuer = @issuer, sso_subject = @subject WHERE email = @email AND branch_id = @branch_id RETURNING *;

-- name: MainBranchID :one
SELECT id FROM branches WHERE slug = 'main';

-- name: SearchUsers :many
SELECT sqlc.embed(u), coalesce(m.name, '') AS manager_name FROM users u LEFT JOIN users m ON m.id = u.manager_id
WHERE u.branch_id = @branch_id AND u.search LIKE '%' || search_text(@query::text) || '%' AND u.id > @after_id
ORDER BY u.id LIMIT @max_rows;

-- name: ActiveUserNames :many
-- Only of the users of this branch who can still sign in.
SELECT name FROM users WHERE id = ANY(@ids::bigint[]) AND branch_id = @branch_id AND disabled_at IS NULL ORDER BY name;

-- name: BranchForHost :one
-- BASE_URL and unassigned aliases continue to serve the main branch.
SELECT id FROM branches WHERE id = coalesce(
  (SELECT id FROM branches WHERE domain <> '' AND domain = @host::text),
  (SELECT id FROM branches WHERE slug = 'main'));

-- name: BranchBySlug :one
SELECT id FROM branches WHERE slug = @slug;

-- name: CreateBranch :one
INSERT INTO branches (slug, name, display_name, domain)
VALUES (@slug, @name, @name, @domain) RETURNING id;
