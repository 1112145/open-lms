-- +goose Up
-- The green of the current design. Sites that never chose a color follow it.
ALTER TABLE branches ALTER COLUMN color SET DEFAULT '#12695c';
UPDATE branches SET color = '#12695c' WHERE color = '#0f766e';

-- +goose Down
UPDATE branches SET color = '#0f766e' WHERE color = '#12695c';
ALTER TABLE branches ALTER COLUMN color SET DEFAULT '#0f766e';
