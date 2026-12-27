-- +goose Up
ALTER TABLE branches
  -- Whether people can create an account themselves.
  ADD COLUMN signup_open boolean NOT NULL DEFAULT false,
  -- The email domains that they can use. Empty means any.
  ADD COLUMN signup_domains text[] NOT NULL DEFAULT '{}',
  -- Whether an administrator has to approve them.
  ADD COLUMN signup_approval boolean NOT NULL DEFAULT true;

-- People who want an account. They become users once they have opened the link in an email and,
-- if needed, an administrator has approved them.
CREATE TABLE signups (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches,
  email text NOT NULL UNIQUE CHECK (email = lower(email)),
  name text NOT NULL,
  locale text NOT NULL CHECK (locale IN ('en', 'vi')),
  -- The link in the latest email, and until when it works.
  token_hash bytea UNIQUE,
  expires_at timestamptz NOT NULL DEFAULT now() + interval '7 days',
  password_hash text,
  -- Set once the link has been opened. From then on the person waits for approval.
  confirmed_at timestamptz
);
CREATE INDEX signups_waiting ON signups (branch_id, confirmed_at) WHERE confirmed_at IS NOT NULL;
CREATE INDEX signups_expiry ON signups (expires_at) WHERE confirmed_at IS NULL;

-- +goose Down
DROP TABLE signups;
ALTER TABLE branches DROP COLUMN signup_open, DROP COLUMN signup_domains, DROP COLUMN signup_approval;
