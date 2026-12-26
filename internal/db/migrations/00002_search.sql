-- +goose Up
CREATE EXTENSION IF NOT EXISTS unaccent SCHEMA public;
CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public;

-- Lower case without diacritics, so that "dao tao" finds "Đào tạo". Marked immutable, which
-- generated columns need. That holds as long as nobody edits the unaccent dictionary.
CREATE FUNCTION search_text(t text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
RETURN lower(public.unaccent('public.unaccent'::regdictionary, normalize(t, NFC)));

ALTER TABLE users ADD COLUMN search text NOT NULL GENERATED ALWAYS AS (search_text(name || ' ' || email)) STORED;
CREATE INDEX users_search ON users USING gin (search public.gin_trgm_ops);

-- +goose Down
ALTER TABLE users DROP COLUMN search;
DROP FUNCTION search_text;
