-- +goose Up
-- The schema as GORM AutoMigrate and the hand-written SQL of Migrate left it
-- in the last release before goose. Every statement is idempotent, so a
-- database that release migrated accepts this migration unchanged, and an
-- empty one gets the same schema.
--
-- Data fix-ups that release still ran on every start (merging duplicate OIDC
-- subjects, retiring LDAP links, deleting local accounts, revoking MCP tokens
-- without grants) are gone: a database tileserve-go v7.0.0 migrated has had
-- them applied. An older database has to be started with v7.0.0 once first.

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND (table_name, column_name) IN (
              ('users', 'password_hash'), ('users', 'ldap_dn'),
              ('groups', 'ldap_group_dn'), ('sync_remotes', 'remote_api_key_id'))
    ) THEN
        RAISE EXCEPTION 'the database predates tileserve-go v7.0.0: start v7.0.0 on it once, then upgrade';
    END IF;
END
$$;
-- +goose StatementEnd

-- Login sessions and refresh tokens went with server-side sign-in.
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS login_sessions;

-- users.id is only referenced by maps.owner_id; everything else keys off
-- username. The permission defaults are only for rows inserted without them:
-- the store always writes every flag.
CREATE TABLE IF NOT EXISTS users (
    id bigserial PRIMARY KEY,
    username text NOT NULL,
    can_create boolean NOT NULL DEFAULT true,
    can_edit boolean NOT NULL DEFAULT true,
    can_delete boolean NOT NULL DEFAULT true,
    can_edit_geo_objects boolean NOT NULL DEFAULT true,
    can_delete_geo_objects boolean NOT NULL DEFAULT true,
    can_view_all boolean NOT NULL DEFAULT false,
    can_view_all_versions boolean NOT NULL DEFAULT false,
    is_admin boolean NOT NULL DEFAULT true,
    oidc_issuer text NOT NULL DEFAULT '',
    oidc_subject text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username ON users (username);
-- '' means "not linked", so the partial unique indexes exclude it.
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_oidc_subject_unique ON users (oidc_subject) WHERE oidc_subject <> '';

CREATE TABLE IF NOT EXISTS sync_remotes (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    base_url text NOT NULL,
    poll_interval_sec bigint NOT NULL DEFAULT 300,
    enabled boolean NOT NULL DEFAULT true,
    sync_all_maps boolean NOT NULL DEFAULT true,
    sync_new_maps boolean NOT NULL DEFAULT false,
    sync_geo_objects boolean NOT NULL DEFAULT false,
    last_sync_at timestamptz,
    last_sync_status text NOT NULL DEFAULT '',
    last_sync_error text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    updated_by text NOT NULL
);

-- last_version includes deleted versions, so a version number is never
-- reused. owner is a GORM leftover that nothing reads or writes (00002 drops
-- it).
CREATE TABLE IF NOT EXISTS maps (
    uuid uuid PRIMARY KEY,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    current_version text NOT NULL DEFAULT '',
    last_version bigint NOT NULL DEFAULT 0,
    visible_to_all boolean NOT NULL DEFAULT false,
    anonymous_allowed boolean NOT NULL DEFAULT false,
    address_sync_enabled boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    updated_by text NOT NULL,
    owner_id bigint NOT NULL,
    sync_remote_id uuid,
    owner text
);

CREATE TABLE IF NOT EXISTS map_versions (
    map_uuid uuid NOT NULL,
    version text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    bounds jsonb,
    PRIMARY KEY (map_uuid, version)
);

CREATE TABLE IF NOT EXISTS geo_objects (
    uuid uuid PRIMARY KEY,
    map_uuid uuid NOT NULL,
    version text NOT NULL,
    name text NOT NULL,
    external_id text NOT NULL DEFAULT '',
    latitude numeric NOT NULL,
    longitude numeric NOT NULL,
    street text NOT NULL DEFAULT '',
    housenumber text NOT NULL DEFAULT '',
    postcode text NOT NULL DEFAULT '',
    city text NOT NULL DEFAULT '',
    city_district text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    updated_by text NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_geo_objects_map_version ON geo_objects (map_uuid, version);

CREATE TABLE IF NOT EXISTS map_version_layers (
    map_uuid uuid NOT NULL,
    version text NOT NULL,
    name text NOT NULL,
    data jsonb NOT NULL,
    color text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    updated_by text NOT NULL,
    PRIMARY KEY (map_uuid, version, name)
);

CREATE TABLE IF NOT EXISTS geo_object_groups (
    map_uuid uuid NOT NULL,
    version text NOT NULL,
    name text NOT NULL,
    color text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    updated_by text NOT NULL,
    PRIMARY KEY (map_uuid, version, name)
);

-- map_uuid and version are redundant with the geo object's, so the group
-- foreign key can reference geo_object_groups' composite key.
CREATE TABLE IF NOT EXISTS geo_object_group_members (
    geo_object_uuid uuid NOT NULL,
    group_name text NOT NULL,
    map_uuid uuid NOT NULL,
    version text NOT NULL,
    PRIMARY KEY (geo_object_uuid, group_name)
);

CREATE INDEX IF NOT EXISTS idx_geo_object_group_members_group ON geo_object_group_members (map_uuid, version, group_name);

CREATE TABLE IF NOT EXISTS map_permissions (
    map_uuid uuid NOT NULL,
    username text NOT NULL,
    can_view boolean NOT NULL DEFAULT false,
    can_edit boolean NOT NULL DEFAULT false,
    can_delete boolean NOT NULL DEFAULT false,
    can_edit_geo_objects boolean NOT NULL DEFAULT false,
    can_delete_geo_objects boolean NOT NULL DEFAULT false,
    can_view_all_versions boolean NOT NULL DEFAULT false,
    granted_at timestamptz NOT NULL DEFAULT now(),
    granted_by text NOT NULL,
    PRIMARY KEY (map_uuid, username)
);

CREATE TABLE IF NOT EXISTS provider_logouts (
    id text PRIMARY KEY,
    issuer text NOT NULL,
    subject text NOT NULL DEFAULT '',
    sid text NOT NULL DEFAULT '',
    issued_at timestamptz NOT NULL,
    origin text NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    announced_at timestamptz
);

CREATE INDEX IF NOT EXISTS idx_provider_logouts_issued_at ON provider_logouts (issued_at);

CREATE TABLE IF NOT EXISTS map_version_aliases (
    map_uuid uuid NOT NULL,
    alias text NOT NULL,
    version text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    updated_by text NOT NULL,
    PRIMARY KEY (map_uuid, alias)
);

-- id is the JWT kid the key's holder signs with; only its public key is
-- stored.
CREATE TABLE IF NOT EXISTS api_keys (
    id uuid PRIMARY KEY,
    public_key_pem text NOT NULL DEFAULT '',
    username text NOT NULL,
    name text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    last_used_at timestamptz,
    revoked_at timestamptz,
    scoped boolean NOT NULL DEFAULT false
);

CREATE INDEX IF NOT EXISTS idx_api_keys_username ON api_keys (username);

CREATE TABLE IF NOT EXISTS mcp_tokens (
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
    revoked_at timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_mcp_tokens_token_hash ON mcp_tokens (token_hash);
CREATE INDEX IF NOT EXISTS idx_mcp_tokens_username ON mcp_tokens (username);

CREATE TABLE IF NOT EXISTS mcp_token_maps (
    token_id uuid NOT NULL,
    map_uuid uuid NOT NULL,
    PRIMARY KEY (token_id, map_uuid)
);

CREATE TABLE IF NOT EXISTS api_tokens (
    id uuid PRIMARY KEY,
    username text NOT NULL,
    name text NOT NULL DEFAULT '',
    token_hash text NOT NULL,
    hint text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL DEFAULT '',
    expires_at timestamptz,
    revoked_at timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_api_tokens_token_hash ON api_tokens (token_hash);
CREATE INDEX IF NOT EXISTS idx_api_tokens_username ON api_tokens (username);

CREATE TABLE IF NOT EXISTS sync_remote_maps (
    remote_id uuid NOT NULL,
    map_uuid uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (remote_id, map_uuid)
);

-- An empty versions array or NULL means every version of the map.
CREATE TABLE IF NOT EXISTS api_key_scopes (
    api_key_id uuid NOT NULL,
    map_uuid uuid NOT NULL,
    versions text[],
    granted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (api_key_id, map_uuid)
);

CREATE INDEX IF NOT EXISTS idx_api_key_scopes_api_key ON api_key_scopes (api_key_id);

CREATE TABLE IF NOT EXISTS audit_logs (
    id bigserial PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    actor text NOT NULL,
    action text NOT NULL,
    entity_type text NOT NULL,
    entity_id text NOT NULL DEFAULT '',
    detail text NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_occurred_at ON audit_logs (occurred_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_entity ON audit_logs (entity_type, entity_id);
CREATE INDEX IF NOT EXISTS idx_audit_logs_actor ON audit_logs (actor);

CREATE TABLE IF NOT EXISTS groups (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    can_create boolean NOT NULL DEFAULT false,
    can_edit boolean NOT NULL DEFAULT false,
    can_delete boolean NOT NULL DEFAULT false,
    can_edit_geo_objects boolean NOT NULL DEFAULT false,
    can_delete_geo_objects boolean NOT NULL DEFAULT false,
    can_view_all boolean NOT NULL DEFAULT false,
    can_view_all_versions boolean NOT NULL DEFAULT false,
    is_admin boolean NOT NULL DEFAULT false,
    oidc_group_claim text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    updated_by text NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_groups_name ON groups (name);
CREATE UNIQUE INDEX IF NOT EXISTS idx_groups_oidc_claim ON groups (oidc_group_claim) WHERE oidc_group_claim <> '';

CREATE TABLE IF NOT EXISTS group_members (
    group_id uuid NOT NULL,
    username text NOT NULL,
    synced_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, username)
);

CREATE INDEX IF NOT EXISTS idx_group_members_username ON group_members (username);

CREATE TABLE IF NOT EXISTS group_map_permissions (
    map_uuid uuid NOT NULL,
    group_id uuid NOT NULL,
    can_view boolean NOT NULL DEFAULT false,
    can_edit boolean NOT NULL DEFAULT false,
    can_delete boolean NOT NULL DEFAULT false,
    can_edit_geo_objects boolean NOT NULL DEFAULT false,
    can_delete_geo_objects boolean NOT NULL DEFAULT false,
    can_view_all_versions boolean NOT NULL DEFAULT false,
    granted_at timestamptz NOT NULL DEFAULT now(),
    granted_by text NOT NULL,
    PRIMARY KEY (map_uuid, group_id)
);

-- The outcome of a map's last push to the address server, apart from maps so
-- frequent status writes don't touch the cached map rows.
CREATE TABLE IF NOT EXISTS address_sync_states (
    map_uuid uuid PRIMARY KEY,
    last_sync_at timestamptz NOT NULL,
    status text NOT NULL,
    message text NOT NULL DEFAULT '',
    synced bigint NOT NULL DEFAULT 0,
    skipped bigint NOT NULL DEFAULT 0
);

-- PostgreSQL has no ADD CONSTRAINT IF NOT EXISTS, so each foreign key is
-- looked up by name first. They are hand-written, as they were under GORM, so
-- each relationship's on-delete behaviour is plain to see.
-- +goose StatementBegin
DO $$
DECLARE
    fk record;
BEGIN
    FOR fk IN SELECT * FROM (VALUES
        ('fk_maps_owner', 'maps', 'FOREIGN KEY (owner_id) REFERENCES users (id)'),
        ('fk_maps_sync_remote', 'maps', 'FOREIGN KEY (sync_remote_id) REFERENCES sync_remotes (id) ON DELETE SET NULL'),
        ('fk_map_versions_map', 'map_versions', 'FOREIGN KEY (map_uuid) REFERENCES maps (uuid) ON DELETE CASCADE'),
        ('fk_geo_objects_map_version', 'geo_objects', 'FOREIGN KEY (map_uuid, version) REFERENCES map_versions (map_uuid, version) ON DELETE CASCADE'),
        ('fk_map_version_layers_map_version', 'map_version_layers', 'FOREIGN KEY (map_uuid, version) REFERENCES map_versions (map_uuid, version) ON DELETE CASCADE'),
        ('fk_geo_object_groups_map_version', 'geo_object_groups', 'FOREIGN KEY (map_uuid, version) REFERENCES map_versions (map_uuid, version) ON DELETE CASCADE'),
        ('fk_geo_object_group_members_object', 'geo_object_group_members', 'FOREIGN KEY (geo_object_uuid) REFERENCES geo_objects (uuid) ON DELETE CASCADE'),
        ('fk_geo_object_group_members_group', 'geo_object_group_members', 'FOREIGN KEY (map_uuid, version, group_name) REFERENCES geo_object_groups (map_uuid, version, name) ON DELETE CASCADE'),
        ('fk_map_permissions_map', 'map_permissions', 'FOREIGN KEY (map_uuid) REFERENCES maps (uuid) ON DELETE CASCADE'),
        ('fk_map_permissions_user', 'map_permissions', 'FOREIGN KEY (username) REFERENCES users (username) ON DELETE CASCADE'),
        ('fk_map_version_aliases_map', 'map_version_aliases', 'FOREIGN KEY (map_uuid) REFERENCES maps (uuid) ON DELETE CASCADE'),
        ('fk_map_version_aliases_map_version', 'map_version_aliases', 'FOREIGN KEY (map_uuid, version) REFERENCES map_versions (map_uuid, version) ON DELETE CASCADE'),
        ('fk_api_keys_user', 'api_keys', 'FOREIGN KEY (username) REFERENCES users (username) ON DELETE CASCADE'),
        ('fk_mcp_tokens_user', 'mcp_tokens', 'FOREIGN KEY (username) REFERENCES users (username) ON DELETE CASCADE'),
        ('fk_mcp_token_maps_token', 'mcp_token_maps', 'FOREIGN KEY (token_id) REFERENCES mcp_tokens (id) ON DELETE CASCADE'),
        ('fk_mcp_token_maps_map', 'mcp_token_maps', 'FOREIGN KEY (map_uuid) REFERENCES maps (uuid) ON DELETE CASCADE'),
        ('fk_api_tokens_user', 'api_tokens', 'FOREIGN KEY (username) REFERENCES users (username) ON DELETE CASCADE'),
        ('fk_sync_remote_maps_remote', 'sync_remote_maps', 'FOREIGN KEY (remote_id) REFERENCES sync_remotes (id) ON DELETE CASCADE'),
        ('fk_api_key_scopes_key', 'api_key_scopes', 'FOREIGN KEY (api_key_id) REFERENCES api_keys (id) ON DELETE CASCADE'),
        ('fk_api_key_scopes_map', 'api_key_scopes', 'FOREIGN KEY (map_uuid) REFERENCES maps (uuid) ON DELETE CASCADE'),
        ('fk_group_members_group', 'group_members', 'FOREIGN KEY (group_id) REFERENCES groups (id) ON DELETE CASCADE'),
        ('fk_group_members_user', 'group_members', 'FOREIGN KEY (username) REFERENCES users (username) ON DELETE CASCADE'),
        ('fk_group_map_permissions_map', 'group_map_permissions', 'FOREIGN KEY (map_uuid) REFERENCES maps (uuid) ON DELETE CASCADE'),
        ('fk_group_map_permissions_group', 'group_map_permissions', 'FOREIGN KEY (group_id) REFERENCES groups (id) ON DELETE CASCADE'),
        ('fk_address_sync_states_map', 'address_sync_states', 'FOREIGN KEY (map_uuid) REFERENCES maps (uuid) ON DELETE CASCADE')
    ) AS c (name, tbl, def)
    LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = fk.name) THEN
            EXECUTE format('ALTER TABLE %I ADD CONSTRAINT %I %s', fk.tbl, fk.name, fk.def);
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd
