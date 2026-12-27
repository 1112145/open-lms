-- +goose Up
ALTER TABLE files
  -- What pages show instead of the file: a PDF of a document. Null means the file itself.
  ADD COLUMN view text CHECK (view IN ('waiting', 'failed', 'pdf'));
CREATE INDEX files_waiting ON files (created_at) WHERE view = 'waiting';
UPDATE files SET view = 'waiting' WHERE name ~* '\.(docx?|docm|odt|rtf|pptx?|pptm|ppsx?|odp)$';

-- +goose Down
ALTER TABLE files DROP COLUMN view;
