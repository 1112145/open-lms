-- name: Reminders :one
SELECT reminder_days, overdue_every FROM branches WHERE id = @id;

-- name: SetReminders :exec
UPDATE branches SET reminder_days = @reminder_days, overdue_every = @overdue_every WHERE id = @id;

-- name: TakeReminders :many
-- Finds the courses whose learners should get an email today, and marks them as reminded. Each
-- due date has some days on which that happens. It counts only if such a day came after the
-- course was assigned and after the last email. That also covers days on which nothing ran, and
-- due dates that were changed. It is not the learner's turn while work waits for a grade.
WITH due AS (
  SELECT e.user_id, e.course_id, u.manager_id, (t.today > d.due)::boolean AS overdue, t.today
  FROM enrollments e
  JOIN courses c ON c.id = e.course_id
  JOIN users u ON u.id = e.user_id
  JOIN branches b ON b.id = u.branch_id
  CROSS JOIN LATERAL (SELECT (@now::timestamptz AT TIME ZONE @zone::text)::date AS today) t
  CROSS JOIN LATERAL (
    SELECT (e.due_at AT TIME ZONE @zone::text)::date AS due, (e.assigned_at AT TIME ZONE @zone::text)::date AS assigned
  ) d
  WHERE e.completed_at IS NULL AND e.due_at < @now::timestamptz + interval '91 days'
    AND c.published_at IS NOT NULL AND u.disabled_at IS NULL
    AND NOT e.handed_in
    AND greatest(d.assigned, e.reminded_on) < CASE
      WHEN t.today <= d.due THEN (SELECT max(d.due - n) FROM unnest(b.reminder_days) n WHERE d.due - n <= t.today)
      -- The day after the due date, and then every few days.
      WHEN b.overdue_every > 0 THEN t.today - (t.today - d.due - 1) % b.overdue_every
    END
  FOR UPDATE OF e SKIP LOCKED
)
UPDATE enrollments e SET reminded_on = due.today FROM due
WHERE e.user_id = due.user_id AND e.course_id = due.course_id
RETURNING e.user_id, due.manager_id, due.overdue;

-- name: Contact :one
-- What an email to someone needs. People who cannot sign in get none.
SELECT u.id, u.branch_id, u.name, u.email, u.locale, b.domain, b.reminder_days FROM users u JOIN branches b ON b.id = u.branch_id
WHERE u.id = @id AND u.disabled_at IS NULL;

-- name: DueCourses :many
SELECT c.id, c.published_title AS title, e.due_at::timestamptz AS due_at
FROM enrollments e JOIN courses c ON c.id = e.course_id
WHERE e.user_id = @user_id AND e.completed_at IS NULL AND e.due_at < @before::timestamptz AND c.published_at IS NOT NULL
  AND NOT e.handed_in
ORDER BY e.due_at, c.id;

-- name: OverdueInTeam :many
-- What the people who report directly to this manager have not completed in time.
SELECT u.name, c.published_title AS title, e.due_at::timestamptz AS due_at
FROM users u JOIN enrollments e ON e.user_id = u.id JOIN courses c ON c.id = e.course_id
WHERE u.manager_id = @manager_id::bigint AND u.disabled_at IS NULL
  AND e.completed_at IS NULL AND e.due_at < now() AND c.published_at IS NOT NULL
  AND NOT e.handed_in
ORDER BY u.name, u.id, e.due_at, c.id;
