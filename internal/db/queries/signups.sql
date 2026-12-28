-- name: SignupSettings :one
SELECT signup_open, signup_domains, signup_approval FROM branches WHERE id = @id;

-- name: SetSignupSettings :exec
UPDATE branches SET signup_open = @signup_open, signup_domains = @signup_domains, signup_approval = @signup_approval WHERE id = @id;

-- name: SignUp :exec
-- Anybody can send this for any address, so it changes nothing about someone who has confirmed
-- theirs.
INSERT INTO signups (branch_id, email, name, locale) VALUES (@branch_id, @email, @name, @locale)
ON CONFLICT (email) DO UPDATE SET name = excluded.name, locale = excluded.locale WHERE signups.confirmed_at IS NULL AND signups.branch_id = excluded.branch_id;

-- name: SetSignupToken :one
UPDATE signups s SET token_hash = @token_hash, expires_at = @expires_at FROM branches b
WHERE s.email = @email AND b.id = s.branch_id RETURNING s.locale, b.domain;

-- name: LockSignupByToken :one
SELECT sqlc.embed(s), b.signup_open, b.signup_approval FROM signups s JOIN branches b ON b.id = s.branch_id
WHERE s.token_hash = @token_hash AND s.expires_at > now() FOR UPDATE OF s;

-- name: ConfirmSignup :exec
UPDATE signups SET password_hash = @password_hash, confirmed_at = coalesce(confirmed_at, now()), token_hash = NULL WHERE id = @id;

-- name: AddConfirmedSignup :execrows
-- For someone whose address has been checked elsewhere. Changes nothing if they wait already.
INSERT INTO signups (branch_id, email, name, locale, confirmed_at) VALUES (@branch_id, @email, @name, @locale, now())
ON CONFLICT (email) DO UPDATE SET name = excluded.name, locale = excluded.locale, confirmed_at = now(), token_hash = NULL
WHERE signups.confirmed_at IS NULL AND signups.branch_id = excluded.branch_id;

-- name: WaitingPassword :one
SELECT password_hash FROM signups WHERE email = @email AND branch_id = @branch_id AND confirmed_at IS NOT NULL;

-- name: WaitingSignups :many
-- Someone may have been given an account in the meantime.
SELECT s.id, s.name, s.email, s.confirmed_at::timestamptz AS confirmed_at FROM signups s
WHERE s.branch_id = @branch_id AND s.confirmed_at IS NOT NULL AND NOT EXISTS (SELECT FROM users u WHERE u.email = s.email)
ORDER BY s.confirmed_at, s.id LIMIT @max_rows;

-- name: TakeSignup :one
DELETE FROM signups WHERE id = @id AND branch_id = @branch_id AND confirmed_at IS NOT NULL RETURNING *;

-- name: DeleteSignup :exec
DELETE FROM signups WHERE id = @id;

-- name: DeleteOldSignups :exec
DELETE FROM signups s WHERE s.confirmed_at IS NULL AND s.expires_at < now();

-- name: DeleteSignupsOfUsers :exec
-- They got their account in another way.
DELETE FROM signups s USING users u WHERE u.email = s.email;

-- name: ActiveAdmins :many
SELECT id FROM users WHERE branch_id = @branch_id AND role = 'admin' AND disabled_at IS NULL ORDER BY id;
