-- +goose Up
ALTER TABLE product ADD COLUMN category_id   TEXT NOT NULL DEFAULT '';
ALTER TABLE product ADD COLUMN category_path TEXT NOT NULL DEFAULT '';

-- +goose Down
SELECT 1; -- DROP COLUMN requires SQLite ≥3.35 / PostgreSQL; no-op keeps portability
