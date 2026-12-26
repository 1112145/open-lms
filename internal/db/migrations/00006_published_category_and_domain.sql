-- +goose Up
-- Copied when the course is published, like the other published_* columns.
ALTER TABLE courses ADD COLUMN published_category text NOT NULL DEFAULT '';
UPDATE courses c SET published_category = k.name
FROM categories k WHERE k.id = c.category_id AND c.published_at IS NOT NULL;

-- The site's own domain, for links in emails. When it is empty, they use BASE_URL.
ALTER TABLE branches ADD COLUMN domain text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE branches DROP COLUMN domain;
ALTER TABLE courses DROP COLUMN published_category;
