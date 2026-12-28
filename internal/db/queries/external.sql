-- name: StartLTI :exec
INSERT INTO lti_hints(user_id,course_id,lesson_id,hint,expires_at)
VALUES (@user_id,@course_id,@lesson_id,@hint,now()+interval '5 minutes')
ON CONFLICT(user_id,course_id,lesson_id) DO UPDATE SET hint=excluded.hint,expires_at=excluded.expires_at;

-- name: ConsumeLTI :one
DELETE FROM lti_hints WHERE user_id=@user_id AND hint=@hint AND expires_at>now() RETURNING course_id,lesson_id;

-- name: CMI5Unit :one
SELECT p.url,e.assigned_at FROM enrollments e JOIN published_lessons p ON p.course_id=e.course_id
WHERE e.user_id=@user_id AND e.course_id=@course_id AND p.lesson_id=@lesson_id AND p.kind='cmi5';
