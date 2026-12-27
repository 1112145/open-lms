-- name: HandIn :one
-- Replaces work that has not been graded yet.
WITH enrolled AS (
  UPDATE enrollments SET handed_in = true WHERE user_id = @user_id AND course_id = @course_id
)
INSERT INTO submissions (user_id, course_id, lesson_id, submitted_at, body)
VALUES (@user_id, @course_id, @lesson_id, now(), @body)
ON CONFLICT (course_id, user_id, lesson_id) WHERE waiting
DO UPDATE SET submitted_at = excluded.submitted_at, body = excluded.body RETURNING id;

-- name: RemoveFiles :exec
-- Files that are no longer part of the work. The worker deletes them later.
UPDATE files SET submission_id = NULL WHERE submission_id = @submission_id::bigint AND NOT (id = ANY(@keep::uuid[]));

-- name: HandInFiles :execrows
UPDATE files SET submission_id = @submission_id::bigint
WHERE id = ANY(@ids::uuid[]) AND uploaded_by = @user_id AND course_id = @course_id::bigint AND ready
  AND (submission_id IS NULL OR submission_id = @submission_id::bigint);

-- name: LearnerSubmissions :many
-- Everything that a learner has handed in for a lesson, newest first.
SELECT s.id, s.submitted_at, s.body, s.graded_at, s.score, s.passed, s.feedback, s.archived, coalesce(g.name, '') AS graded_by
FROM submissions s LEFT JOIN users g ON g.id = s.graded_by
WHERE s.user_id = @user_id AND s.course_id = @course_id AND s.lesson_id = @lesson_id ORDER BY s.id DESC;

-- name: SubmissionFiles :many
SELECT submission_id::bigint AS submission_id, id, name, content_type, size FROM files
WHERE submission_id = ANY(@ids::bigint[]) ORDER BY created_at, id;

-- name: WaitingSubmissions :many
-- Work to grade, oldest first. People who no longer have the course or cannot sign in are left out.
SELECT s.id, s.submitted_at, l.title AS lesson, u.name, u.email
FROM submissions s JOIN users u ON u.id = s.user_id
JOIN enrollments e ON e.user_id = s.user_id AND e.course_id = s.course_id
JOIN published_lessons l ON l.course_id = s.course_id AND l.lesson_id = s.lesson_id
WHERE s.course_id = @course_id AND s.waiting AND u.disabled_at IS NULL AND s.id > @after_id
  AND (@query::text = '' OR u.search LIKE '%' || search_text(@query::text) || '%')
ORDER BY s.id LIMIT @max_rows;

-- name: GradedSubmissions :many
SELECT s.id, s.submitted_at, l.title AS lesson, u.name, u.email, s.score, s.passed
FROM submissions s JOIN users u ON u.id = s.user_id
JOIN published_lessons l ON l.course_id = s.course_id AND l.lesson_id = s.lesson_id
WHERE s.course_id = @course_id AND s.graded_at IS NOT NULL AND s.id < @before_id
  AND (@query::text = '' OR u.search LIKE '%' || search_text(@query::text) || '%')
ORDER BY s.id DESC LIMIT @max_rows;

-- name: CountWaiting :many
-- How much there is to grade in each of these courses. The same work as in WaitingSubmissions.
SELECT s.course_id, count(*)::int AS waiting
FROM submissions s JOIN users u ON u.id = s.user_id
JOIN enrollments e ON e.user_id = s.user_id AND e.course_id = s.course_id
WHERE s.course_id = ANY(@course_ids::bigint[]) AND s.waiting AND u.disabled_at IS NULL
GROUP BY s.course_id;

-- name: Submission :one
SELECT s.user_id, s.lesson_id, l.title, l.body, l.settings, u.name, u.email
FROM submissions s JOIN users u ON u.id = s.user_id
JOIN published_lessons l ON l.course_id = s.course_id AND l.lesson_id = s.lesson_id
WHERE s.id = @id AND s.course_id = @course_id;

-- name: Grade :execrows
-- Only the latest work can be graded, and only while it looks like it did to the person who
-- grades it. A pass is final, because the learner may have a certificate for it.
WITH graded AS (
  UPDATE submissions s SET score = @score::int, passed = @passed, feedback = @feedback, graded_by = @graded_by::bigint, graded_at = now()
  WHERE s.id = @id AND s.submitted_at = @submitted_at AND NOT s.passed AND NOT s.archived
    AND NOT EXISTS (
      SELECT FROM submissions n WHERE n.user_id = s.user_id AND n.course_id = s.course_id AND n.lesson_id = s.lesson_id AND n.id > s.id
    )
  RETURNING s.id, s.user_id, s.course_id
)
UPDATE enrollments e SET handed_in = EXISTS (
  SELECT FROM submissions s WHERE s.user_id = e.user_id AND s.course_id = e.course_id AND s.waiting AND s.id <> graded.id
)
FROM graded WHERE e.user_id = graded.user_id AND e.course_id = graded.course_id;

-- name: ArchiveRemovedWork :exec
-- After publishing, nobody can grade the work for lessons that are gone.
WITH gone AS (
  UPDATE submissions s SET archived = true WHERE s.course_id = @course_id AND s.waiting
    AND NOT EXISTS (SELECT FROM published_lessons l WHERE l.course_id = s.course_id AND l.lesson_id = s.lesson_id)
  RETURNING s.id, s.user_id
)
UPDATE enrollments e SET handed_in = EXISTS (
  SELECT FROM submissions s WHERE s.user_id = e.user_id AND s.course_id = e.course_id AND s.waiting AND s.id NOT IN (SELECT id FROM gone)
)
WHERE e.course_id = @course_id AND e.user_id IN (SELECT user_id FROM gone);

-- name: GradedEmail :one
SELECT u.name, u.email, u.locale, b.domain, s.course_id, s.lesson_id, c.published_title AS course, l.title AS lesson,
  s.score::int AS score, s.passed, s.feedback
FROM submissions s JOIN users u ON u.id = s.user_id JOIN branches b ON b.id = u.branch_id
JOIN courses c ON c.id = s.course_id JOIN published_lessons l ON l.course_id = s.course_id AND l.lesson_id = s.lesson_id
WHERE s.id = @id AND s.graded_at IS NOT NULL AND u.disabled_at IS NULL;

-- name: TakeGraders :many
-- Finds the authors of courses with work to grade, once a day.
UPDATE users o SET told_to_grade_on = (@now::timestamptz AT TIME ZONE @zone::text)::date
WHERE o.id IN (SELECT c.owner_id FROM submissions s JOIN courses c ON c.id = s.course_id WHERE s.waiting)
  AND o.told_to_grade_on IS DISTINCT FROM (@now::timestamptz AT TIME ZONE @zone::text)::date
  AND o.disabled_at IS NULL AND o.role <> 'learner'
RETURNING o.id;

-- name: WaitingByCourse :many
-- What the author of courses has to grade. The same work as in WaitingSubmissions.
SELECT c.id, c.published_title AS title, count(*)::int AS waiting, min(s.submitted_at)::timestamptz AS since
FROM submissions s JOIN courses c ON c.id = s.course_id JOIN users u ON u.id = s.user_id
JOIN enrollments e ON e.user_id = s.user_id AND e.course_id = s.course_id
WHERE s.waiting AND c.owner_id = @owner_id AND u.disabled_at IS NULL
GROUP BY c.id ORDER BY since, c.id;
