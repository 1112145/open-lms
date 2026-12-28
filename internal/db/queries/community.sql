-- name: RankingsEnabled :one
SELECT leaderboard FROM branches WHERE id = @id;

-- name: SetRankings :exec
UPDATE branches SET leaderboard = @enabled WHERE id = @id;

-- name: Rankings :many
-- One hundred points per completed course and ten per finished lesson.
WITH scores AS (
  SELECT u.id, u.name, count(e.completed_at)::int AS finished,
    (count(e.completed_at)*100 + coalesce(sum(e.lessons_done),0)*10)::int AS points
  FROM users u JOIN enrollments e ON e.user_id = u.id
  WHERE u.branch_id = @branch_id AND u.disabled_at IS NULL
  GROUP BY u.id
), ranked AS (
  SELECT *, row_number() OVER (ORDER BY points DESC, id)::int AS place FROM scores WHERE points > 0
)
SELECT * FROM ranked WHERE place <= 10 OR id = @user_id ORDER BY place, id;

-- name: CourseSkills :many
SELECT skill, roles FROM course_skills WHERE course_id = @course_id ORDER BY skill;

-- name: ClearCourseSkills :exec
DELETE FROM course_skills WHERE course_id = @course_id;

-- name: AddCourseSkill :exec
INSERT INTO course_skills(course_id, skill, roles) VALUES (@course_id, @skill, @roles);

-- name: MySkills :many
SELECT s.skill, e.course_id, c.published_title AS title, (e.completed_at IS NOT NULL)::boolean AS earned
FROM enrollments e JOIN courses c ON c.id = e.course_id JOIN course_skills s ON s.course_id = e.course_id
WHERE e.user_id = @user_id AND @role::text = ANY(s.roles)
ORDER BY s.skill, earned DESC, e.course_id;

-- name: CoursePosts :many
SELECT p.id, p.body, p.rating, p.created_at, p.author_id, u.name, p.learner_id, coalesce(l.name,'') AS learner
FROM course_posts p JOIN users u ON u.id = p.author_id LEFT JOIN users l ON l.id = p.learner_id
WHERE p.course_id = @course_id AND p.id < @before_id
  AND (p.learner_id IS NULL OR p.learner_id = @viewer::bigint OR @moderator::boolean)
ORDER BY p.id DESC LIMIT 51;

-- name: CourseStars :one
SELECT count(*)::int AS reviews, coalesce(avg(rating),0)::float8 AS stars
FROM course_posts WHERE course_id = @course_id AND rating > 0;

-- name: AddPost :exec
INSERT INTO course_posts (course_id, author_id, learner_id, body, rating)
VALUES (@course_id, @author_id, sqlc.narg('learner_id'), @body, @rating)
ON CONFLICT (course_id,author_id) WHERE rating > 0 DO UPDATE
SET rating = excluded.rating, body = excluded.body, created_at = now();

-- name: RemovePost :execrows
DELETE FROM course_posts WHERE id = @id AND course_id = @course_id AND (@moderator::boolean OR author_id = @author_id);
