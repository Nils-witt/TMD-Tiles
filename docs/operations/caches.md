# Read-only caches

A cache is a second instance of the whole stack, for example in a vehicle, that holds a read-only copy of the data and stays usable without a connection. How to set one up, and how it is registered, is in the [API's docs](https://github.com/Nils-witt/TMD-API/blob/main/docs/operations/caches.md); the mechanism is [tmd-kit's](https://github.com/Nils-witt/TMD-Kit/blob/main/docs/user/replica.md). This page is about tmd-tiles.

It is independent of the [sync between instances](../runtime/sync.md), which mirrors single maps between servers that stay writable.

The server takes part with the identity of its stack's API: mount the API's `KEYS_DIR` read-only at `INSTANCE_KEYS_DIR` and set `INSTANCE_API_URL`. The API has to start first. The server's own `KEYS_DIR` stays as it is.

## At the cloud

With `INSTANCE_ROLE=cloud` the server records every change and serves it below `/api/replica/` to the caches registered at the API. The database grows by up to two snapshots of the replicated tables and 30 days of changes. Once a minute it also hashes the archives of new versions (`map_version_archives`); the first time, that reads every archive once. Remove `INSTANCE_ROLE` to stop: the next start empties the log.

## At a cache

Set `INSTANCE_ROLE=cache`, `CLOUD_URL`, `CLOUD_SERVER_ID` and `CLOUD_PUBLIC_KEY_FILE`, and once, as a superuser, let the database role apply changes without triggers: `GRANT SET ON PARAMETER session_replication_role TO tiles;`

It follows the cloud's tmd-tiles, and other caches at their `tiles_url` while the cloud can't be reached. A cache

- refuses every change with 403 and the problem type `urn:universam:problem:read-only-instance`, `/mcp` included, as it is only spoken with POST. The web UI still shows its buttons;
- runs no sync with other tile servers, pushes nothing to the address server, and prunes and backfills nothing;
- accepts the offline passes of the cloud's API besides access tokens, for reading only. It asks the API of its own stack at most once a minute whether the user may still sign in;
- creates no accounts and leaves the groups as the cloud has them. Who never signed in at the cloud's tile server can't sign in at a cache;
- accepts none of the cloud's API keys, API tokens and MCP tokens.

Update the cloud first, then the caches: they exchange data only at the same database schema.

## The tiles

The rows arrive first, then each version's archive: the current versions of all maps, then those an alias names, then the rest, the newest first. Until its archive has arrived, a version is listed but has no tiles. A cache needs the disk space of the cloud's `DATA_ROOT`, and while a version arrives, that version's twice.

An interrupted download continues where it stopped. One slower than `REPLICA_FILES_MIN_RATE` (KiB/s, over 30 seconds) is paused for ten minutes, so that a weak link stays free for the changes of all services. It keeps what arrived, so big versions get there in the end, but slowly: load a new cache at the station.

Each complete version has its archive's SHA-256 in `archives/<map uuid>_<version>.sha256`. A version the cloud deleted is deleted at the cache too, but only one with such a file: what a server stored before it became a cache stays on the disk.

## What leaves the cloud

Everything but `api_keys`, `api_key_scopes`, `api_tokens`, `mcp_tokens`, `mcp_token_scopes` and `upload_sessions`, and the audit entries about keys and tokens. So a cache holds all maps, also those only some users may see, with the accounts and permissions that decide it. Protect its disk accordingly. The list is `ReplicaTables` in `internal/infrastructure/postgres/replica.go`; the server refuses to start with a table that is not in it.

## Monitoring

`GET /api/status` holds

- `replica`: `epoch`, `position` and `synced_at`. A cache's rows are up to date when its `position` equals the cloud's in the same epoch; `synced_at` is when they last were.
- `versions_missing`, at a cache: how many versions had no tiles yet when it last looked.
