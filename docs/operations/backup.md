# Backup and restore

A complete backup has three parts:

| Part | Contents | If it is lost |
| --- | --- | --- |
| PostgreSQL | Maps, versions, layers, geo objects, users, groups, permissions, API keys, API and MCP tokens, sync remotes, audit log | Everything but the tile files |
| `<data-root>` | Each version's tiles and `index.json` under `<map uuid>/<version>/`, and the archives under `archives/` | The tiles. The archives and indexes are rebuilt at startup, so they can be left out of a backup |
| `<keys-dir>` | `server.key`, `server.pub`, `server.uuid` | A new key or UUID has to be registered again on every sync remote |

A [read-only cache](caches.md) needs no backup: it gets everything from the cloud again.

Back up the database (e.g. `pg_dump -Fc`) and `<data-root>` at the same time. The easiest way to do that is to stop
the server, or to take a snapshot of the volumes. If an upload or deletion runs between the two copies, a restore
may have versions without files or files without versions. Restore all three parts together, and test a restore
from time to time.
