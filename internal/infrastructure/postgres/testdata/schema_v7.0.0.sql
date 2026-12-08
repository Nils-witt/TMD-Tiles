--
-- PostgreSQL database dump
--


-- Dumped from database version 17.12
-- Dumped by pg_dump version 17.12

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: address_sync_states; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.address_sync_states (
    map_uuid uuid NOT NULL,
    last_sync_at timestamp with time zone NOT NULL,
    status text NOT NULL,
    message text DEFAULT ''::text NOT NULL,
    synced bigint DEFAULT 0 NOT NULL,
    skipped bigint DEFAULT 0 NOT NULL
);


--
-- Name: api_key_scopes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.api_key_scopes (
    api_key_id uuid NOT NULL,
    map_uuid uuid NOT NULL,
    versions text[],
    granted_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: api_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.api_keys (
    id uuid NOT NULL,
    public_key_pem text DEFAULT ''::text NOT NULL,
    username text NOT NULL,
    name text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text NOT NULL,
    last_used_at timestamp with time zone,
    revoked_at timestamp with time zone,
    scoped boolean DEFAULT false NOT NULL
);


--
-- Name: api_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.api_tokens (
    id uuid NOT NULL,
    username text NOT NULL,
    name text DEFAULT ''::text NOT NULL,
    token_hash text NOT NULL,
    hint text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text DEFAULT ''::text NOT NULL,
    expires_at timestamp with time zone,
    revoked_at timestamp with time zone
);


--
-- Name: audit_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.audit_logs (
    id bigint NOT NULL,
    occurred_at timestamp with time zone DEFAULT now() NOT NULL,
    actor text NOT NULL,
    action text NOT NULL,
    entity_type text NOT NULL,
    entity_id text DEFAULT ''::text NOT NULL,
    detail text DEFAULT ''::text NOT NULL
);


--
-- Name: audit_logs_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.audit_logs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: audit_logs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.audit_logs_id_seq OWNED BY public.audit_logs.id;


--
-- Name: geo_object_group_members; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.geo_object_group_members (
    geo_object_uuid uuid NOT NULL,
    group_name text NOT NULL,
    map_uuid uuid NOT NULL,
    version text NOT NULL
);


--
-- Name: geo_object_groups; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.geo_object_groups (
    map_uuid uuid NOT NULL,
    version text NOT NULL,
    name text NOT NULL,
    color text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text NOT NULL,
    updated_by text NOT NULL
);


--
-- Name: geo_objects; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.geo_objects (
    uuid uuid NOT NULL,
    map_uuid uuid NOT NULL,
    version text NOT NULL,
    name text NOT NULL,
    external_id text DEFAULT ''::text NOT NULL,
    latitude numeric NOT NULL,
    longitude numeric NOT NULL,
    street text DEFAULT ''::text NOT NULL,
    housenumber text DEFAULT ''::text NOT NULL,
    postcode text DEFAULT ''::text NOT NULL,
    city text DEFAULT ''::text NOT NULL,
    city_district text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text NOT NULL,
    updated_by text NOT NULL
);


--
-- Name: group_map_permissions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.group_map_permissions (
    map_uuid uuid NOT NULL,
    group_id uuid NOT NULL,
    can_view boolean DEFAULT false NOT NULL,
    can_edit boolean DEFAULT false NOT NULL,
    can_delete boolean DEFAULT false NOT NULL,
    can_edit_geo_objects boolean DEFAULT false NOT NULL,
    can_delete_geo_objects boolean DEFAULT false NOT NULL,
    can_view_all_versions boolean DEFAULT false NOT NULL,
    granted_at timestamp with time zone DEFAULT now() NOT NULL,
    granted_by text NOT NULL
);


--
-- Name: group_members; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.group_members (
    group_id uuid NOT NULL,
    username text NOT NULL,
    synced_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: groups; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.groups (
    id uuid NOT NULL,
    name text NOT NULL,
    can_create boolean DEFAULT false NOT NULL,
    can_edit boolean DEFAULT false NOT NULL,
    can_delete boolean DEFAULT false NOT NULL,
    can_edit_geo_objects boolean DEFAULT false NOT NULL,
    can_delete_geo_objects boolean DEFAULT false NOT NULL,
    can_view_all boolean DEFAULT false NOT NULL,
    can_view_all_versions boolean DEFAULT false NOT NULL,
    is_admin boolean DEFAULT false NOT NULL,
    oidc_group_claim text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text NOT NULL,
    updated_by text NOT NULL
);


--
-- Name: login_sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.login_sessions (
    id uuid NOT NULL,
    username text NOT NULL,
    oidc_sid text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp with time zone
);


--
-- Name: map_permissions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.map_permissions (
    map_uuid uuid NOT NULL,
    username text NOT NULL,
    can_view boolean DEFAULT false NOT NULL,
    can_edit boolean DEFAULT false NOT NULL,
    can_delete boolean DEFAULT false NOT NULL,
    can_edit_geo_objects boolean DEFAULT false NOT NULL,
    can_delete_geo_objects boolean DEFAULT false NOT NULL,
    can_view_all_versions boolean DEFAULT false NOT NULL,
    granted_at timestamp with time zone DEFAULT now() NOT NULL,
    granted_by text NOT NULL
);


--
-- Name: map_version_aliases; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.map_version_aliases (
    map_uuid uuid NOT NULL,
    alias text NOT NULL,
    version text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text NOT NULL,
    updated_by text NOT NULL
);


--
-- Name: map_version_layers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.map_version_layers (
    map_uuid uuid NOT NULL,
    version text NOT NULL,
    name text NOT NULL,
    data jsonb NOT NULL,
    color text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text NOT NULL,
    updated_by text NOT NULL
);


--
-- Name: map_versions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.map_versions (
    map_uuid uuid NOT NULL,
    version text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text NOT NULL,
    bounds jsonb
);


--
-- Name: maps; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.maps (
    uuid uuid NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    current_version text DEFAULT ''::text NOT NULL,
    last_version bigint DEFAULT 0 NOT NULL,
    visible_to_all boolean DEFAULT false NOT NULL,
    anonymous_allowed boolean DEFAULT false NOT NULL,
    address_sync_enabled boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text NOT NULL,
    updated_by text NOT NULL,
    owner_id bigint NOT NULL,
    sync_remote_id uuid,
    owner text
);


--
-- Name: mcp_token_maps; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mcp_token_maps (
    token_id uuid NOT NULL,
    map_uuid uuid NOT NULL
);


--
-- Name: mcp_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mcp_tokens (
    id uuid NOT NULL,
    username text NOT NULL,
    name text DEFAULT ''::text NOT NULL,
    token_hash text NOT NULL,
    hint text DEFAULT ''::text NOT NULL,
    maps_read boolean DEFAULT false NOT NULL,
    maps_write boolean DEFAULT false NOT NULL,
    maps_delete boolean DEFAULT false NOT NULL,
    layers_read boolean DEFAULT false NOT NULL,
    layers_write boolean DEFAULT false NOT NULL,
    layers_delete boolean DEFAULT false NOT NULL,
    geo_objects_read boolean DEFAULT false NOT NULL,
    geo_objects_write boolean DEFAULT false NOT NULL,
    geo_objects_delete boolean DEFAULT false NOT NULL,
    create_maps boolean DEFAULT false NOT NULL,
    all_maps boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone,
    last_used_at timestamp with time zone,
    revoked_at timestamp with time zone
);


--
-- Name: provider_logouts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.provider_logouts (
    id text NOT NULL,
    issuer text NOT NULL,
    subject text DEFAULT ''::text NOT NULL,
    sid text DEFAULT ''::text NOT NULL,
    issued_at timestamp with time zone NOT NULL,
    origin text NOT NULL,
    received_at timestamp with time zone DEFAULT now() NOT NULL,
    announced_at timestamp with time zone
);


--
-- Name: refresh_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.refresh_tokens (
    token_hash text NOT NULL,
    username text NOT NULL,
    session_id uuid,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp with time zone
);


--
-- Name: sync_remote_maps; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sync_remote_maps (
    remote_id uuid NOT NULL,
    map_uuid uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: sync_remotes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sync_remotes (
    id uuid NOT NULL,
    name text NOT NULL,
    base_url text NOT NULL,
    poll_interval_sec bigint DEFAULT 300 NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    sync_all_maps boolean DEFAULT true NOT NULL,
    sync_new_maps boolean DEFAULT false NOT NULL,
    sync_geo_objects boolean DEFAULT false NOT NULL,
    last_sync_at timestamp with time zone,
    last_sync_status text DEFAULT ''::text NOT NULL,
    last_sync_error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text NOT NULL,
    updated_by text NOT NULL
);


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id bigint NOT NULL,
    username text NOT NULL,
    can_create boolean DEFAULT true NOT NULL,
    can_edit boolean DEFAULT true NOT NULL,
    can_delete boolean DEFAULT true NOT NULL,
    can_edit_geo_objects boolean DEFAULT true NOT NULL,
    can_delete_geo_objects boolean DEFAULT true NOT NULL,
    can_view_all boolean DEFAULT false NOT NULL,
    can_view_all_versions boolean DEFAULT false NOT NULL,
    is_admin boolean DEFAULT true NOT NULL,
    oidc_issuer text DEFAULT ''::text NOT NULL,
    oidc_subject text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: users_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.users_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: users_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.users_id_seq OWNED BY public.users.id;


--
-- Name: audit_logs id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs ALTER COLUMN id SET DEFAULT nextval('public.audit_logs_id_seq'::regclass);


--
-- Name: users id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users ALTER COLUMN id SET DEFAULT nextval('public.users_id_seq'::regclass);


--
-- Name: address_sync_states address_sync_states_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.address_sync_states
    ADD CONSTRAINT address_sync_states_pkey PRIMARY KEY (map_uuid);


--
-- Name: api_key_scopes api_key_scopes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_key_scopes
    ADD CONSTRAINT api_key_scopes_pkey PRIMARY KEY (api_key_id, map_uuid);


--
-- Name: api_keys api_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_keys
    ADD CONSTRAINT api_keys_pkey PRIMARY KEY (id);


--
-- Name: api_tokens api_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_tokens
    ADD CONSTRAINT api_tokens_pkey PRIMARY KEY (id);


--
-- Name: audit_logs audit_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);


--
-- Name: geo_object_group_members geo_object_group_members_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.geo_object_group_members
    ADD CONSTRAINT geo_object_group_members_pkey PRIMARY KEY (geo_object_uuid, group_name);


--
-- Name: geo_object_groups geo_object_groups_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.geo_object_groups
    ADD CONSTRAINT geo_object_groups_pkey PRIMARY KEY (map_uuid, version, name);


--
-- Name: geo_objects geo_objects_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.geo_objects
    ADD CONSTRAINT geo_objects_pkey PRIMARY KEY (uuid);


--
-- Name: group_map_permissions group_map_permissions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.group_map_permissions
    ADD CONSTRAINT group_map_permissions_pkey PRIMARY KEY (map_uuid, group_id);


--
-- Name: group_members group_members_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.group_members
    ADD CONSTRAINT group_members_pkey PRIMARY KEY (group_id, username);


--
-- Name: groups groups_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.groups
    ADD CONSTRAINT groups_pkey PRIMARY KEY (id);


--
-- Name: login_sessions login_sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.login_sessions
    ADD CONSTRAINT login_sessions_pkey PRIMARY KEY (id);


--
-- Name: map_permissions map_permissions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.map_permissions
    ADD CONSTRAINT map_permissions_pkey PRIMARY KEY (map_uuid, username);


--
-- Name: map_version_aliases map_version_aliases_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.map_version_aliases
    ADD CONSTRAINT map_version_aliases_pkey PRIMARY KEY (map_uuid, alias);


--
-- Name: map_version_layers map_version_layers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.map_version_layers
    ADD CONSTRAINT map_version_layers_pkey PRIMARY KEY (map_uuid, version, name);


--
-- Name: map_versions map_versions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.map_versions
    ADD CONSTRAINT map_versions_pkey PRIMARY KEY (map_uuid, version);


--
-- Name: maps maps_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.maps
    ADD CONSTRAINT maps_pkey PRIMARY KEY (uuid);


--
-- Name: mcp_token_maps mcp_token_maps_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_token_maps
    ADD CONSTRAINT mcp_token_maps_pkey PRIMARY KEY (token_id, map_uuid);


--
-- Name: mcp_tokens mcp_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_tokens
    ADD CONSTRAINT mcp_tokens_pkey PRIMARY KEY (id);


--
-- Name: provider_logouts provider_logouts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.provider_logouts
    ADD CONSTRAINT provider_logouts_pkey PRIMARY KEY (id);


--
-- Name: refresh_tokens refresh_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT refresh_tokens_pkey PRIMARY KEY (token_hash);


--
-- Name: sync_remote_maps sync_remote_maps_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sync_remote_maps
    ADD CONSTRAINT sync_remote_maps_pkey PRIMARY KEY (remote_id, map_uuid);


--
-- Name: sync_remotes sync_remotes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sync_remotes
    ADD CONSTRAINT sync_remotes_pkey PRIMARY KEY (id);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: idx_api_key_scopes_api_key; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_key_scopes_api_key ON public.api_key_scopes USING btree (api_key_id);


--
-- Name: idx_api_keys_username; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_keys_username ON public.api_keys USING btree (username);


--
-- Name: idx_api_tokens_token_hash; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_api_tokens_token_hash ON public.api_tokens USING btree (token_hash);


--
-- Name: idx_api_tokens_username; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_tokens_username ON public.api_tokens USING btree (username);


--
-- Name: idx_audit_logs_actor; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_actor ON public.audit_logs USING btree (actor);


--
-- Name: idx_audit_logs_entity; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_entity ON public.audit_logs USING btree (entity_type, entity_id);


--
-- Name: idx_audit_logs_occurred_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_occurred_at ON public.audit_logs USING btree (occurred_at DESC, id DESC);


--
-- Name: idx_geo_object_group_members_group; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_geo_object_group_members_group ON public.geo_object_group_members USING btree (map_uuid, version, group_name);


--
-- Name: idx_geo_objects_map_version; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_geo_objects_map_version ON public.geo_objects USING btree (map_uuid, version);


--
-- Name: idx_group_members_username; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_group_members_username ON public.group_members USING btree (username);


--
-- Name: idx_groups_name; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_groups_name ON public.groups USING btree (name);


--
-- Name: idx_groups_oidc_claim; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_groups_oidc_claim ON public.groups USING btree (oidc_group_claim) WHERE (oidc_group_claim <> ''::text);


--
-- Name: idx_login_sessions_oidc_sid; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_login_sessions_oidc_sid ON public.login_sessions USING btree (oidc_sid) WHERE (oidc_sid <> ''::text);


--
-- Name: idx_login_sessions_username; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_login_sessions_username ON public.login_sessions USING btree (username);


--
-- Name: idx_mcp_tokens_token_hash; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_mcp_tokens_token_hash ON public.mcp_tokens USING btree (token_hash);


--
-- Name: idx_mcp_tokens_username; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mcp_tokens_username ON public.mcp_tokens USING btree (username);


--
-- Name: idx_provider_logouts_issued_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_provider_logouts_issued_at ON public.provider_logouts USING btree (issued_at);


--
-- Name: idx_refresh_tokens_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_refresh_tokens_session ON public.refresh_tokens USING btree (session_id);


--
-- Name: idx_users_oidc_subject_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_oidc_subject_unique ON public.users USING btree (oidc_subject) WHERE (oidc_subject <> ''::text);


--
-- Name: idx_users_username; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_username ON public.users USING btree (username);


--
-- Name: address_sync_states fk_address_sync_states_map; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.address_sync_states
    ADD CONSTRAINT fk_address_sync_states_map FOREIGN KEY (map_uuid) REFERENCES public.maps(uuid) ON DELETE CASCADE;


--
-- Name: api_key_scopes fk_api_key_scopes_key; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_key_scopes
    ADD CONSTRAINT fk_api_key_scopes_key FOREIGN KEY (api_key_id) REFERENCES public.api_keys(id) ON DELETE CASCADE;


--
-- Name: api_key_scopes fk_api_key_scopes_map; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_key_scopes
    ADD CONSTRAINT fk_api_key_scopes_map FOREIGN KEY (map_uuid) REFERENCES public.maps(uuid) ON DELETE CASCADE;


--
-- Name: api_keys fk_api_keys_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_keys
    ADD CONSTRAINT fk_api_keys_user FOREIGN KEY (username) REFERENCES public.users(username) ON DELETE CASCADE;


--
-- Name: api_tokens fk_api_tokens_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_tokens
    ADD CONSTRAINT fk_api_tokens_user FOREIGN KEY (username) REFERENCES public.users(username) ON DELETE CASCADE;


--
-- Name: geo_object_group_members fk_geo_object_group_members_group; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.geo_object_group_members
    ADD CONSTRAINT fk_geo_object_group_members_group FOREIGN KEY (map_uuid, version, group_name) REFERENCES public.geo_object_groups(map_uuid, version, name) ON DELETE CASCADE;


--
-- Name: geo_object_group_members fk_geo_object_group_members_object; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.geo_object_group_members
    ADD CONSTRAINT fk_geo_object_group_members_object FOREIGN KEY (geo_object_uuid) REFERENCES public.geo_objects(uuid) ON DELETE CASCADE;


--
-- Name: geo_object_groups fk_geo_object_groups_map_version; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.geo_object_groups
    ADD CONSTRAINT fk_geo_object_groups_map_version FOREIGN KEY (map_uuid, version) REFERENCES public.map_versions(map_uuid, version) ON DELETE CASCADE;


--
-- Name: geo_objects fk_geo_objects_map_version; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.geo_objects
    ADD CONSTRAINT fk_geo_objects_map_version FOREIGN KEY (map_uuid, version) REFERENCES public.map_versions(map_uuid, version) ON DELETE CASCADE;


--
-- Name: group_map_permissions fk_group_map_permissions_group; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.group_map_permissions
    ADD CONSTRAINT fk_group_map_permissions_group FOREIGN KEY (group_id) REFERENCES public.groups(id) ON DELETE CASCADE;


--
-- Name: group_map_permissions fk_group_map_permissions_map; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.group_map_permissions
    ADD CONSTRAINT fk_group_map_permissions_map FOREIGN KEY (map_uuid) REFERENCES public.maps(uuid) ON DELETE CASCADE;


--
-- Name: group_members fk_group_members_group; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.group_members
    ADD CONSTRAINT fk_group_members_group FOREIGN KEY (group_id) REFERENCES public.groups(id) ON DELETE CASCADE;


--
-- Name: group_members fk_group_members_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.group_members
    ADD CONSTRAINT fk_group_members_user FOREIGN KEY (username) REFERENCES public.users(username) ON DELETE CASCADE;


--
-- Name: login_sessions fk_login_sessions_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.login_sessions
    ADD CONSTRAINT fk_login_sessions_user FOREIGN KEY (username) REFERENCES public.users(username) ON DELETE CASCADE;


--
-- Name: map_permissions fk_map_permissions_map; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.map_permissions
    ADD CONSTRAINT fk_map_permissions_map FOREIGN KEY (map_uuid) REFERENCES public.maps(uuid) ON DELETE CASCADE;


--
-- Name: map_permissions fk_map_permissions_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.map_permissions
    ADD CONSTRAINT fk_map_permissions_user FOREIGN KEY (username) REFERENCES public.users(username) ON DELETE CASCADE;


--
-- Name: map_version_aliases fk_map_version_aliases_map; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.map_version_aliases
    ADD CONSTRAINT fk_map_version_aliases_map FOREIGN KEY (map_uuid) REFERENCES public.maps(uuid) ON DELETE CASCADE;


--
-- Name: map_version_aliases fk_map_version_aliases_map_version; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.map_version_aliases
    ADD CONSTRAINT fk_map_version_aliases_map_version FOREIGN KEY (map_uuid, version) REFERENCES public.map_versions(map_uuid, version) ON DELETE CASCADE;


--
-- Name: map_version_layers fk_map_version_layers_map_version; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.map_version_layers
    ADD CONSTRAINT fk_map_version_layers_map_version FOREIGN KEY (map_uuid, version) REFERENCES public.map_versions(map_uuid, version) ON DELETE CASCADE;


--
-- Name: map_versions fk_map_versions_map; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.map_versions
    ADD CONSTRAINT fk_map_versions_map FOREIGN KEY (map_uuid) REFERENCES public.maps(uuid) ON DELETE CASCADE;


--
-- Name: maps fk_maps_owner; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.maps
    ADD CONSTRAINT fk_maps_owner FOREIGN KEY (owner_id) REFERENCES public.users(id);


--
-- Name: maps fk_maps_sync_remote; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.maps
    ADD CONSTRAINT fk_maps_sync_remote FOREIGN KEY (sync_remote_id) REFERENCES public.sync_remotes(id) ON DELETE SET NULL;


--
-- Name: mcp_token_maps fk_mcp_token_maps_map; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_token_maps
    ADD CONSTRAINT fk_mcp_token_maps_map FOREIGN KEY (map_uuid) REFERENCES public.maps(uuid) ON DELETE CASCADE;


--
-- Name: mcp_token_maps fk_mcp_token_maps_token; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_token_maps
    ADD CONSTRAINT fk_mcp_token_maps_token FOREIGN KEY (token_id) REFERENCES public.mcp_tokens(id) ON DELETE CASCADE;


--
-- Name: mcp_tokens fk_mcp_tokens_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_tokens
    ADD CONSTRAINT fk_mcp_tokens_user FOREIGN KEY (username) REFERENCES public.users(username) ON DELETE CASCADE;


--
-- Name: refresh_tokens fk_refresh_tokens_session; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT fk_refresh_tokens_session FOREIGN KEY (session_id) REFERENCES public.login_sessions(id) ON DELETE CASCADE;


--
-- Name: refresh_tokens fk_refresh_tokens_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT fk_refresh_tokens_user FOREIGN KEY (username) REFERENCES public.users(username) ON DELETE CASCADE;


--
-- Name: sync_remote_maps fk_sync_remote_maps_remote; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sync_remote_maps
    ADD CONSTRAINT fk_sync_remote_maps_remote FOREIGN KEY (remote_id) REFERENCES public.sync_remotes(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--
