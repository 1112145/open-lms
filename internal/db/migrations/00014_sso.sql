-- +goose Up
ALTER TABLE users
  -- The account at Google or Microsoft with which the user signed in last.
  ADD COLUMN sso_issuer text,
  ADD COLUMN sso_subject text,
  ADD CONSTRAINT users_sso UNIQUE (sso_issuer, sso_subject);

-- +goose Down
ALTER TABLE users DROP COLUMN sso_issuer, DROP COLUMN sso_subject;
