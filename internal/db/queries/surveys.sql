-- name: PublishedSurveys :many
SELECT lesson_id, title, settings FROM published_lessons WHERE course_id = @course_id AND kind = 'survey' ORDER BY position;

-- name: AddSurveyResponse :exec
INSERT INTO survey_responses (id, course_id, lesson_id, user_id, submitted_at, answers)
VALUES (@id, @course_id, @lesson_id, sqlc.narg('user_id'), sqlc.narg('submitted_at'), @answers);

-- name: SurveyResponses :many
-- One batch, newest first. The order of anonymous responses means nothing.
SELECT r.id, r.submitted_at, r.answers, coalesce(u.name, '') AS name, coalesce(u.email, '') AS email
FROM survey_responses r LEFT JOIN users u ON u.id = r.user_id
WHERE r.course_id = @course_id AND r.lesson_id = @lesson_id AND r.id < @before_id
ORDER BY r.id DESC LIMIT @max_rows;
