-- +goose Up
-- AI assistants such as Claude, ChatGPT and Gemini work for a person, with the rights of that
-- person. Each site chooses which ones may connect. None can at first.
ALTER TABLE branches
  ADD COLUMN assistants text[] NOT NULL DEFAULT '{}',
  -- They can also change things, not only read.
  ADD COLUMN assistants_write boolean NOT NULL DEFAULT false;

-- Other apps that an administrator has added. These have an ID and a secret of their own.
CREATE TABLE apps (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches ON DELETE CASCADE,
  name text NOT NULL,
  redirect_uri text NOT NULL,
  secret_hash bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX apps_branch ON apps (branch_id, id);

-- What a person has allowed one assistant or app. Deleting the row takes it all back.
CREATE TABLE connections (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  assistant text,
  app_id bigint REFERENCES apps ON DELETE CASCADE,
  may_write boolean NOT NULL,
  -- Sent with the request for permission, and checked when the assistant collects its tokens.
  client_id text NOT NULL,
  redirect_uri text NOT NULL,
  challenge text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When it last received tokens, which happens about every hour while it is in use.
  used_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((assistant IS NULL) <> (app_id IS NULL))
);
CREATE INDEX connections_user ON connections (user_id, id);
CREATE INDEX connections_app ON connections (app_id);

CREATE TABLE connection_tokens (
  token_hash bytea PRIMARY KEY,
  connection_id bigint NOT NULL REFERENCES connections ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('code', 'access', 'refresh')),
  expires_at timestamptz NOT NULL,
  -- Codes and most refresh tokens work once. A used one stays for some days, because someone who
  -- brings it again may have stolen it.
  used_at timestamptz
);
CREATE INDEX connection_tokens_connection ON connection_tokens (connection_id);
CREATE INDEX connection_tokens_expiry ON connection_tokens (expires_at);

-- For the search of assistants. The parser leaves out the HTML tags by itself.
ALTER TABLE published_lessons ADD COLUMN words tsvector NOT NULL GENERATED ALWAYS AS (
  setweight(to_tsvector('simple', search_text(title)), 'A') || to_tsvector('simple', search_text(left(body, 100000)))
) STORED;

-- +goose Down
ALTER TABLE published_lessons DROP COLUMN words;
DROP TABLE connection_tokens, connections, apps;
ALTER TABLE branches DROP COLUMN assistants_write, DROP COLUMN assistants;
