# Sync between instances

A tile server can mirror maps from other tile servers. Admins set it up on the **Sync** page.

## Setting up a remote

1. The Sync page shows this server's public key and UUID. On each remote, register both as an API key for a user (the remote's **Users** tab → API keys, with this server's UUID as the key's ID), and give that user access to the maps to mirror.
2. Here, register the remote with its `https://` base URL (`SYNC_ALLOW_HTTP` allows `http://`) and a poll interval in seconds, then narrow the mirrored maps down with **Select maps**.
3. Runs follow the poll interval and the remote's `/ws` events. **Sync now** starts one immediately, and **Logs** shows the outcome of past runs.

Mirrored maps are read-only here, except for their permissions and owner.

## How it works

[`internal/infrastructure/sync`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/infrastructure/sync) mirrors maps from other tile servers.

- `Manager` reconciles `sync_remotes` rows into one worker goroutine per remote. It starts, stops and restarts
  workers when their config changes. `Reconcile` and `Trigger` let the admin API act on a remote immediately.
- Each worker polls on an interval. A listener on the remote's `/ws` also triggers an extra run when something
  changes. That listener only speeds things up: the poll loop is what eventually makes the mirror consistent.
- A remote's base URL must be `https://` (`domain.ValidateBaseURL`), unless `SYNC_ALLOW_HTTP` allows plain
  `http://`. Remotes saved before this check keep running, and the manager logs a warning when it starts one.
- `Client` authenticates as an API key on the remote. Every request carries a new short-lived RS256 JWT, signed
  with this server's key pair, with this server's UUID as `kid` and the remote's UUID (read once from its `/version`)
  as `aud`. The public key has to be registered on the remote as an API key under this server's UUID.
- One run pulls the selected maps, their missing versions, aliases, GeoJSON layers and geo objects. It also deletes
  mirrored maps that disappeared on the remote. The diffing logic (`versionsToPull`, `reconcileAliases`,
  `reconcileGeoObjects`, ...) is pure and unit-tested apart from the database.
- `pullVersion` extracts into a staging directory and rebuilds the index and bounds locally instead of trusting the
  remote's. It records the version last, so a crash only causes the work to be redone.
- Mirrored maps are read-only locally, except for their permissions and owner. Handlers refuse other writes with
  `requireNotSynced` (409).
