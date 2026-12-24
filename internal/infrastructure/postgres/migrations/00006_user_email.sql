-- +goose Up
-- The email address of the account's last access token, by which a client
-- certificate finds the account with PROXY_AUTH_MATCH=email. '' until the
-- account's next sign-in. Not unique: the provider decides who has which.
ALTER TABLE users ADD COLUMN email text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN email;
