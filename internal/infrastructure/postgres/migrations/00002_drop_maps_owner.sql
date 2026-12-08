-- +goose Up
-- GORM's AutoMigrate created maps.owner for the scan-only owner field, which
-- is read from the owning user's username. Nothing ever wrote it.
ALTER TABLE maps DROP COLUMN IF EXISTS owner;

-- +goose Down
ALTER TABLE maps ADD COLUMN IF NOT EXISTS owner text;
