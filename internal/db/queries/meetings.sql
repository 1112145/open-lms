-- name: ScheduleMeeting :one
INSERT INTO meetings (course_id,title,starts_at,minutes,provider,join_url)
VALUES (@course_id,@title,@starts_at,@minutes,@provider,@join_url) RETURNING id;

-- name: Schedule :many
SELECT * FROM meetings WHERE course_id=@course_id ORDER BY starts_at DESC;

-- name: MyMeetings :many
SELECT m.*, (a.user_id IS NOT NULL)::boolean AS attended
FROM enrollments e JOIN meetings m ON m.course_id=e.course_id
LEFT JOIN attendance a ON a.meeting_id=m.id AND a.user_id=e.user_id
WHERE e.user_id=@user_id ORDER BY m.starts_at;

-- name: RemoveMeeting :execrows
DELETE FROM meetings WHERE id=@id AND course_id=@course_id;

-- name: MeetingRoster :many
SELECT u.id, u.name, (a.user_id IS NOT NULL)::boolean AS present
FROM meetings m JOIN enrollments e ON e.course_id=m.course_id JOIN users u ON u.id=e.user_id
LEFT JOIN attendance a ON a.meeting_id=m.id AND a.user_id=u.id
WHERE m.id=@id AND m.course_id=@course_id AND u.id>@after_id ORDER BY u.id LIMIT 51;

-- name: MarkPresent :execrows
INSERT INTO attendance(meeting_id,user_id)
SELECT m.id,e.user_id FROM meetings m JOIN enrollments e ON e.course_id=m.course_id
WHERE m.id=@meeting_id AND m.course_id=@course_id AND e.user_id=@user_id
ON CONFLICT (meeting_id,user_id) DO UPDATE SET user_id=excluded.user_id;

-- name: MarkAbsent :execrows
DELETE FROM attendance a USING meetings m
WHERE m.course_id=@course_id AND m.id=@meeting_id AND a.meeting_id=m.id AND a.user_id=@user_id;
