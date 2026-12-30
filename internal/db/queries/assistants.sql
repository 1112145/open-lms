-- name: AssistantSite :one
-- What the site at this address allows AI assistants.
SELECT b.id, b.domain, b.display_name, b.assistants, b.assistants_write,
  (b.assistants <> '{}' OR EXISTS (SELECT FROM apps a WHERE a.branch_id = b.id))::boolean AS open
FROM branches b WHERE b.id = coalesce(
    (SELECT id FROM branches WHERE domain <> '' AND domain = @host::text),
    (SELECT id FROM branches WHERE slug = 'main'));

-- name: SetAssistants :exec
UPDATE branches SET assistants = @assistants, assistants_write = @assistants_write WHERE id = @id;

-- name: Apps :many
SELECT id, name, redirect_uri, created_at FROM apps WHERE branch_id = @branch_id ORDER BY id;

-- name: App :one
SELECT * FROM apps WHERE id = @id AND branch_id = @branch_id;

-- name: AddApp :one
INSERT INTO apps (branch_id, name, redirect_uri, secret_hash) VALUES (@branch_id, @name, @redirect_uri, @secret_hash) RETURNING id;

-- name: DeleteApp :one
DELETE FROM apps WHERE id = @id AND branch_id = @branch_id RETURNING name;

-- name: Connect :one
INSERT INTO connections (user_id, assistant, app_id, may_write, client_id, redirect_uri, challenge)
VALUES (@user_id, sqlc.narg('assistant'), sqlc.narg('app_id'), @may_write, @client_id, @redirect_uri, @challenge) RETURNING id;

-- name: Connections :many
-- Leaves out those that the assistant has not finished or has not used for a long time.
SELECT c.id, coalesce(c.assistant, a.name, '')::text AS assistant, c.may_write, c.created_at, c.used_at
FROM connections c LEFT JOIN apps a ON a.id = c.app_id
WHERE c.user_id = @user_id AND EXISTS (
  SELECT FROM connection_tokens t WHERE t.connection_id = c.id AND t.kind = 'refresh' AND t.expires_at > now())
ORDER BY c.id DESC;

-- name: Disconnect :one
DELETE FROM connections c WHERE c.id = @id AND c.user_id = @user_id
RETURNING coalesce(c.assistant, (SELECT a.name FROM apps a WHERE a.id = c.app_id), '')::text AS assistant;

-- name: AddToken :exec
INSERT INTO connection_tokens (token_hash, connection_id, kind, expires_at) VALUES (@token_hash, @connection_id, @kind, @expires_at);

-- name: LockToken :one
-- A code or refresh token that an assistant brings to receive new tokens.
SELECT t.used_at, c.id, c.user_id, c.assistant, c.app_id, c.client_id, c.redirect_uri, c.challenge, c.may_write, a.secret_hash
FROM connection_tokens t JOIN connections c ON c.id = t.connection_id JOIN users u ON u.id = c.user_id
LEFT JOIN apps a ON a.id = c.app_id
WHERE t.token_hash = @token_hash AND t.kind = @kind AND t.expires_at > now() AND u.disabled_at IS NULL AND u.branch_id = @branch_id
FOR UPDATE OF t;

-- name: UseToken :exec
UPDATE connection_tokens SET used_at = coalesce(used_at, now()), expires_at = least(expires_at, now() + interval '7 days')
WHERE token_hash = @token_hash;

-- name: ExtendToken :exec
UPDATE connection_tokens SET expires_at = @expires_at WHERE token_hash = @token_hash;

-- name: TouchConnection :exec
UPDATE connections SET used_at = now() WHERE id = @id;

-- name: DeleteConnection :exec
DELETE FROM connections WHERE id = @id;

-- name: RevokeToken :one
-- Ends the whole connection, whichever of its tokens this is.
WITH ended AS (
  DELETE FROM connections c WHERE c.id = (SELECT t.connection_id FROM connection_tokens t WHERE t.token_hash = @token_hash)
  RETURNING c.user_id, c.assistant, c.app_id
)
SELECT u.id, u.branch_id, u.name, coalesce(e.assistant, a.name, '')::text AS assistant
FROM ended e JOIN users u ON u.id = e.user_id LEFT JOIN apps a ON a.id = e.app_id;

-- name: AssistantUser :one
-- The person that an assistant works for. Turning an assistant off stops it at once.
SELECT sqlc.embed(u), (c.may_write AND b.assistants_write)::boolean AS may_write, coalesce(c.assistant, a.name, '')::text AS assistant,
  EXISTS (SELECT FROM users m WHERE m.manager_id = u.id) AS has_team
FROM connection_tokens t JOIN connections c ON c.id = t.connection_id JOIN users u ON u.id = c.user_id
JOIN branches b ON b.id = u.branch_id LEFT JOIN apps a ON a.id = c.app_id
WHERE t.token_hash = @token_hash AND t.kind = 'access' AND t.expires_at > now() AND u.disabled_at IS NULL
  AND u.branch_id = @branch_id AND (c.app_id IS NOT NULL OR c.assistant = ANY(b.assistants));

-- name: DeleteExpiredConnections :exec
-- A connection without tokens was never finished or has not been used for a long time.
WITH expired AS (DELETE FROM connection_tokens WHERE expires_at < now())
DELETE FROM connections c WHERE NOT EXISTS (
  SELECT FROM connection_tokens t WHERE t.connection_id = c.id AND t.expires_at >= now());

-- name: SearchLessons :many
-- Lessons of the person's own courses, and of those that an editor may change. A word that few of
-- these lessons contain counts for more, and so does one in a title.
WITH mine AS (
  SELECT k.assigned, l.course_id, l.lesson_id, c.published_title AS course, l.title,
    setweight(to_tsvector('simple', search_text(c.published_title)), 'B') || l.words AS words
  FROM (
    SELECT e.course_id, true AS assigned FROM enrollments e WHERE e.user_id = @user_id
    UNION ALL
    SELECT o.id, false FROM courses o WHERE @editor::boolean AND o.branch_id = @branch_id AND (@any_course::boolean OR o.owner_id = @user_id)
      AND NOT EXISTS (SELECT FROM enrollments e WHERE e.user_id = @user_id AND e.course_id = o.id)
  ) k JOIN courses c ON c.id = k.course_id JOIN published_lessons l ON l.course_id = c.id
  WHERE c.published_at IS NOT NULL
), terms AS (
  SELECT plainto_tsquery('simple', w.lexeme) AS term
  FROM unnest(to_tsvector('simple', search_text(left(@query::text, 1000)))) w
), weighted AS (
  SELECT t.term, ln(1 + (n.total - n.found + 0.5) / (n.found + 0.5)) AS weight FROM terms t CROSS JOIN LATERAL (
    SELECT count(*) AS total, count(*) FILTER (WHERE m.words @@ t.term) AS found FROM mine m) n
)
SELECT m.assigned, m.course_id, m.lesson_id, m.course, m.title FROM mine m CROSS JOIN LATERAL (
  SELECT sum(ts_rank(m.words, w.term) * w.weight) AS score FROM weighted w WHERE m.words @@ w.term) s
WHERE s.score > 0 ORDER BY s.score DESC, m.course_id DESC, m.lesson_id LIMIT @max_rows;
