-- name: HasPackage :one
SELECT EXISTS(SELECT FROM scorm_packages WHERE file_id = @file_id);

-- name: AddPackage :exec
INSERT INTO scorm_packages (file_id, manifest) VALUES (@file_id, @manifest);

-- name: AddAssets :exec
INSERT INTO scorm_assets (file_id, path, object_id)
SELECT @file_id, unnest(@paths::text[]), unnest(@objects::uuid[]);

-- name: LaunchSCORM :one
-- Rotate the capability every time. A renewed enrollment or a replacement ZIP starts fresh.
INSERT INTO scorm_runs AS r (user_id, course_id, lesson_id, file_id, assigned_at, item)
SELECT e.user_id, e.course_id, l.lesson_id, p.file_id, e.assigned_at, @item
FROM enrollments e JOIN published_lessons l ON l.course_id = e.course_id
JOIN scorm_packages p ON p.file_id = l.file_id
WHERE e.user_id = @user_id AND e.course_id = @course_id AND l.lesson_id = @lesson_id
  AND l.kind = 'scorm' AND @item::int BETWEEN 0 AND jsonb_array_length(p.manifest->'items') - 1
ON CONFLICT (user_id, course_id, lesson_id, item) DO UPDATE SET
  token = excluded.token, expires_at = excluded.expires_at,
  file_id = excluded.file_id, assigned_at = excluded.assigned_at,
  state = CASE WHEN r.file_id = excluded.file_id AND r.assigned_at = excluded.assigned_at THEN r.state END,
  completed = r.file_id = excluded.file_id AND r.assigned_at = excluded.assigned_at AND r.completed
RETURNING token;

-- name: SCORMRun :one
SELECT sqlc.embed(r), p.manifest, u.name FROM scorm_runs r
JOIN users u ON u.id = r.user_id AND u.disabled_at IS NULL
JOIN enrollments e USING (user_id, course_id, assigned_at)
JOIN published_lessons l USING (course_id, lesson_id, file_id)
JOIN scorm_packages p USING (file_id)
WHERE r.token = @token AND r.expires_at > now() AND l.kind = 'scorm';

-- name: SCORMAsset :one
SELECT a.object_id FROM scorm_runs r JOIN scorm_assets a USING (file_id)
JOIN enrollments e USING (user_id, course_id, assigned_at)
JOIN published_lessons l USING (course_id, lesson_id, file_id)
JOIN users u ON u.id = r.user_id AND u.disabled_at IS NULL
WHERE r.token = @token AND r.expires_at > now() AND a.path = @path AND l.kind = 'scorm';

-- name: StoreSCORM :execrows
UPDATE scorm_runs SET state = @state, completed = completed OR @done::boolean WHERE token = @token;

-- name: FinishedSCORM :one
SELECT count(*)::int FROM scorm_runs
WHERE user_id = @user_id AND course_id = @course_id AND lesson_id = @lesson_id
  AND file_id = @file_id AND assigned_at = @assigned_at AND completed;
