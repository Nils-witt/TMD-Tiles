-- +goose Up
-- When the directory disabled the user: until they sign in with a newer access
-- token, no client certificate finds the account. NULL for everyone else.
ALTER TABLE users ADD COLUMN disabled_at timestamptz;

-- +goose Down
ALTER TABLE users DROP COLUMN disabled_at;
