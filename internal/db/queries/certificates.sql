-- name: ListCertificateTemplates :many
SELECT id, name FROM certificate_templates WHERE branch_id = @branch_id ORDER BY name, id;

-- name: CertificateTemplate :one
SELECT t.id, t.name, d.content FROM certificate_templates t JOIN certificate_designs d ON d.id = t.design_id
WHERE t.id = @id AND t.branch_id = @branch_id;

-- name: LockCertificateTemplate :one
SELECT name, design_id FROM certificate_templates WHERE id = @id AND branch_id = @branch_id FOR UPDATE;

-- name: CreateCertificateDesign :one
INSERT INTO certificate_designs (content) VALUES (@content) RETURNING id;

-- name: DeleteUnusedDesign :exec
DELETE FROM certificate_designs d WHERE d.id = @id AND NOT EXISTS (SELECT FROM certificates c WHERE c.design_id = d.id);

-- name: CreateCertificateTemplate :one
INSERT INTO certificate_templates (branch_id, name, design_id) VALUES (@branch_id, @name, @design_id) RETURNING id;

-- name: UpdateCertificateTemplate :exec
UPDATE certificate_templates SET name = @name, design_id = @design_id WHERE id = @id;

-- name: DeleteCertificateTemplate :exec
DELETE FROM certificate_templates WHERE id = @id;

-- name: IssueCertificates :exec
-- Gives a certificate to those of these people who have completed the course, unless they
-- already got one for it. The template is locked, because its old design may be deleted when it
-- is saved.
INSERT INTO certificates (code, user_id, course_id, design_id, name, title, issued_at, expires_at)
SELECT upper(regexp_replace(left(replace(gen_random_uuid()::text, '-', ''), 12), '(....)(?=.)', '\1-', 'g')),
  e.user_id, c.id, t.design_id, u.name, c.published_title, e.completed_at,
  e.completed_at + make_interval(months => c.published_valid_months)
FROM courses c JOIN certificate_templates t ON t.id = c.published_certificate_id
JOIN enrollments e ON e.course_id = c.id JOIN users u ON u.id = e.user_id
WHERE c.id = @course_id AND e.user_id = ANY(@user_ids::bigint[]) AND e.completed_at IS NOT NULL
  AND NOT EXISTS (
    SELECT FROM certificates x WHERE x.user_id = e.user_id AND x.course_id = e.course_id AND x.issued_at >= e.completed_at
  )
FOR SHARE OF t;

-- name: MyCertificates :many
SELECT code, title, issued_at, expires_at FROM certificates WHERE user_id = @user_id ORDER BY issued_at DESC, code;

-- name: Certificate :one
SELECT sqlc.embed(c), d.content, b.domain, u.branch_id, k.owner_id
FROM certificates c JOIN certificate_designs d ON d.id = c.design_id
JOIN users u ON u.id = c.user_id JOIN branches b ON b.id = u.branch_id JOIN courses k ON k.id = c.course_id
WHERE c.code = @code;
