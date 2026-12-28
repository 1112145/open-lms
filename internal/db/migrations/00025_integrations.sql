-- +goose Up
CREATE TABLE api_keys (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  owner_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  name text NOT NULL,
  token_hash bytea NOT NULL UNIQUE,
  scopes text[] NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_keys_owner ON api_keys (owner_id,id);
ALTER TABLE users ADD COLUMN external_id text;
CREATE UNIQUE INDEX users_external ON users (branch_id,external_id) WHERE external_id IS NOT NULL;

-- Only branches configured by the operator enqueue events. Inserting an event
-- and its delivery in the same transaction also handles out-of-order commits.
CREATE TABLE webhook_targets (branch_id bigint PRIMARY KEY REFERENCES branches ON DELETE CASCADE);
CREATE TABLE webhook_outbox (
  event_id bigint PRIMARY KEY REFERENCES events ON DELETE CASCADE,
  branch_id bigint NOT NULL REFERENCES webhook_targets ON DELETE CASCADE,
  attempts int NOT NULL DEFAULT 0,
  available_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX webhook_ready ON webhook_outbox (branch_id,available_at) WHERE attempts < 12;
-- +goose StatementBegin
CREATE FUNCTION enqueue_webhook() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO webhook_outbox(event_id,branch_id)
    SELECT NEW.id,branch_id FROM webhook_targets WHERE branch_id=NEW.branch_id;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER new_event AFTER INSERT ON events FOR EACH ROW EXECUTE FUNCTION enqueue_webhook();

-- +goose Down
DROP TRIGGER new_event ON events;
DROP FUNCTION enqueue_webhook();
DROP TABLE webhook_outbox, webhook_targets, api_keys;
ALTER TABLE users DROP COLUMN external_id;
