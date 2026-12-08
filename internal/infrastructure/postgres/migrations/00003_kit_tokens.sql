-- +goose Up
-- The static tokens move to tmd-kit (unification plan §4.1, D40): the tsapi_
-- and tsmcp_ tokens stop working and are dropped, not carried over, and users
-- issue new ones. tmd-kit's migrations (tokens.Migrate, run right after
-- these) then create api_tokens, mcp_tokens and mcp_token_scopes, so the old
-- tables must be gone first.
DROP TABLE mcp_token_maps;
DROP TABLE mcp_tokens;
DROP TABLE api_tokens;

-- +goose Down
-- Back to the old token tables as the baseline created them, empty: the
-- tokens issued since are gone, and the old ones were dropped for good.
-- tmd-kit's tables go with their version table, so that tokens.Migrate
-- creates them afresh after the next Up.
DROP TABLE mcp_token_scopes;
DROP TABLE mcp_tokens;
DROP TABLE api_tokens;
DROP TABLE tmd_kit_tokens_goose_db_version;

CREATE TABLE mcp_tokens (
    id uuid PRIMARY KEY,
    username text NOT NULL,
    name text NOT NULL DEFAULT '',
    token_hash text NOT NULL,
    hint text NOT NULL DEFAULT '',
    maps_read boolean NOT NULL DEFAULT false,
    maps_write boolean NOT NULL DEFAULT false,
    maps_delete boolean NOT NULL DEFAULT false,
    layers_read boolean NOT NULL DEFAULT false,
    layers_write boolean NOT NULL DEFAULT false,
    layers_delete boolean NOT NULL DEFAULT false,
    geo_objects_read boolean NOT NULL DEFAULT false,
    geo_objects_write boolean NOT NULL DEFAULT false,
    geo_objects_delete boolean NOT NULL DEFAULT false,
    create_maps boolean NOT NULL DEFAULT false,
    all_maps boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz,
    last_used_at timestamptz,
    revoked_at timestamptz,
    CONSTRAINT fk_mcp_tokens_user FOREIGN KEY (username) REFERENCES users (username) ON DELETE CASCADE
);

CREATE UNIQUE INDEX idx_mcp_tokens_token_hash ON mcp_tokens (token_hash);
CREATE INDEX idx_mcp_tokens_username ON mcp_tokens (username);

CREATE TABLE mcp_token_maps (
    token_id uuid NOT NULL,
    map_uuid uuid NOT NULL,
    PRIMARY KEY (token_id, map_uuid),
    CONSTRAINT fk_mcp_token_maps_token FOREIGN KEY (token_id) REFERENCES mcp_tokens (id) ON DELETE CASCADE,
    CONSTRAINT fk_mcp_token_maps_map FOREIGN KEY (map_uuid) REFERENCES maps (uuid) ON DELETE CASCADE
);

CREATE TABLE api_tokens (
    id uuid PRIMARY KEY,
    username text NOT NULL,
    name text NOT NULL DEFAULT '',
    token_hash text NOT NULL,
    hint text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL DEFAULT '',
    expires_at timestamptz,
    revoked_at timestamptz,
    CONSTRAINT fk_api_tokens_user FOREIGN KEY (username) REFERENCES users (username) ON DELETE CASCADE
);

CREATE UNIQUE INDEX idx_api_tokens_token_hash ON api_tokens (token_hash);
CREATE INDEX idx_api_tokens_username ON api_tokens (username);
