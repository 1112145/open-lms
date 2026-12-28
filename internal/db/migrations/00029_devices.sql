-- +goose Up
-- One revocable reader per person, tied to the lifetime of a web session.
CREATE TABLE readers (
 user_id bigint PRIMARY KEY REFERENCES users ON DELETE CASCADE,
 session_hash bytea NOT NULL UNIQUE REFERENCES sessions(token_hash) ON DELETE CASCADE,
 token_hash bytea NOT NULL UNIQUE
);
-- +goose Down
DROP TABLE readers;
