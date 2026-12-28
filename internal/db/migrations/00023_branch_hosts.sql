-- +goose Up
CREATE UNIQUE INDEX branches_domain ON branches (domain) WHERE domain <> '';

-- +goose Down
DROP INDEX branches_domain;
