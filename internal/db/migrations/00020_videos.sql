-- +goose Up
-- Videos can be shown in several qualities, as parts of the format HLS.
ALTER TABLE files DROP CONSTRAINT files_view_check;
ALTER TABLE files ADD CONSTRAINT files_view_check CHECK (view IN ('waiting', 'failed', 'pdf', 'hls'));
UPDATE files SET view = 'waiting' WHERE content_type LIKE 'video/%' AND course_id IS NULL;

-- +goose Down
UPDATE files SET view = NULL WHERE content_type LIKE 'video/%';
ALTER TABLE files DROP CONSTRAINT files_view_check;
ALTER TABLE files ADD CONSTRAINT files_view_check CHECK (view IN ('waiting', 'failed', 'pdf'));
