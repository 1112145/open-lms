-- +goose Up
-- The person someone reports to, who follows their progress. The application makes sure that
-- nobody ends up reporting to themselves through others.
ALTER TABLE users ADD COLUMN manager_id bigint REFERENCES users ON DELETE SET NULL,
  ADD CHECK (manager_id <> id);
CREATE INDEX users_manager ON users (manager_id, id);

-- +goose Down
ALTER TABLE users DROP COLUMN manager_id;
