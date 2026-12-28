-- +goose Up
CREATE INDEX events_branch_time ON events (branch_id, created_at) INCLUDE (action);

-- +goose Down
DROP INDEX events_branch_time;
