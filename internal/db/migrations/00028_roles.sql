-- +goose Up
-- A custom role grants extra permissions on top of a built-in role. Keeping
-- its immutable grants on the user lets every existing authorization check
-- (including workers and scheduled reports) see them without another query.
CREATE TABLE custom_roles (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 branch_id bigint NOT NULL REFERENCES branches ON DELETE CASCADE,
 name text NOT NULL,
 permissions text[] NOT NULL,
 UNIQUE (branch_id,name),
 UNIQUE (branch_id,id,permissions)
);
ALTER TABLE users ADD COLUMN custom_role_id bigint,
 ADD COLUMN grants text[] NOT NULL DEFAULT '{}',
 ADD FOREIGN KEY (branch_id,custom_role_id,grants) REFERENCES custom_roles(branch_id,id,permissions),
 ADD CHECK (custom_role_id IS NOT NULL OR grants='{}');
CREATE INDEX users_custom ON users(custom_role_id) WHERE custom_role_id IS NOT NULL;

-- +goose Down
ALTER TABLE users DROP COLUMN custom_role_id, DROP COLUMN grants;
DROP TABLE custom_roles;
