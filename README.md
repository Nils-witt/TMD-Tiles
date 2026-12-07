# tileserve-go

A self-hosted server for versioned map tile pyramids. Upload a zip of `z/x/y.png` tiles, and tileserve-go stores
each upload as a new version, serves the tiles over HTTP and lets you attach geo objects and GeoJSON layers to each
version. A web UI is built into the binary, and the data lives in Postgres.

## Features

- **Versioned maps.** Every upload becomes a new numbered version with its own history. You can address a version
  by number, by `current` or by a named alias such as `stable`. The server indexes and computes the bounds of each
  version, and builds a downloadable archive for it. Maps can be copied with all their content.
- **Geo objects and layers.** You can attach named points with an address (geo objects, in colourable groups) and
  any number of GeoJSON layers to a map version.
- **Fine-grained access control.** Permission flags can be set per user and per group, and access can be granted
  on a single map. Maps are private by default. Older versions can be hidden from viewers. A map can serve its
  tiles anonymously, and you can disable that server-wide or limit it to certain subnets.
- **Several ways to authenticate:**
  - OpenID Connect SSO, the only way to sign in, with auto-provisioned accounts, group sync from the `groups` claim
    and back-channel logout, shared with the other services over RabbitMQ
  - OIDC access tokens sent directly as bearer tokens
  - RS256-signed API keys, which can be limited to certain maps and versions
  - long-lived API tokens (`tsapi_…`) for scripts and map clients. Each belongs to a user and acts with that user's
    permissions, except on admin-only routes and token management. Users create their own on the API tokens page,
    and admins can issue and revoke them for any user. A token works in the `Authorization: Bearer` header or as
    `?token=` (e.g. in tile URLs), and can expire or stay valid until revoked
- **Sync between instances.** One server can mirror maps, versions, layers and geo objects from other tileserve-go
  servers. Mirrored maps are read-only.
- **Address server integration.** With an [TMD-Address](https://github.com/Nils-witt/TMD-Address) instance
  configured, the geo object forms suggest addresses as you type and can look up the address nearest to a
  position. A per-map switch pushes the current version's geo
  objects there, matched to its streets by name and grouped under the map's name.
- **Realtime updates.** The `/ws` WebSocket pushes change notices, filtered by permission, so clients can refresh
  without polling.
- **MCP server.** `/mcp` lets AI agents read and edit maps, layers and geo objects. They use per-user MCP tokens,
  each limited to the grants it was created with.
- **Audit log.** The server records every mutation, plus account changes made at sign-in and reused refresh tokens.
  Admins can view the log in the UI, and entries are kept for a configurable time.
- **Web UI.** A React app at `/ui/` covers maps (with a preview), users, groups, API keys, API and MCP tokens, sync
  remotes and the audit log.

The REST API is documented in [`internal/webserver/openapi.yaml`](internal/webserver/openapi.yaml), and a running
server serves it at `/openapi.yaml`. For how the server is put together internally, see
[`Architecture.md`](Architecture.md).

## Quick start

The UI is embedded with `go:embed`, so build it before building the Go binary:

```sh
npm --prefix frontend ci && npm --prefix frontend run build
go run ./cmd/tileserve-go \
  -db-dsn "postgres://user:pass@localhost:5432/tileserve?sslmode=disable" \
  -data-root ./data -port 8085 \
  -oidc-issuer-url https://idp.example.com/realms/main \
  -oidc-client-id tileserve -oidc-client-secret "$OIDC_CLIENT_SECRET" \
  -oidc-redirect-url http://localhost:8085/login/oidc/callback \
  -oidc-admin-group tileserve-admins
```

`compose.yaml` provides a matching Postgres. The example connection strings use `sslmode=disable`, which only suits a
local database; see [Production deployment](#production-deployment). OpenID Connect is the only way to sign in, so
the server refuses to start without the four `-oidc-*` login options. Each account is created on its first login,
with no permissions. To get a first admin, set `-oidc-admin-group` to a `groups` claim value: its members become
admins at their next login. Then open http://localhost:8085/ui/ and sign in.

The server also generates its secret for signing login tokens and keeps it in `<keys-dir>/jwt.secret`. To set it
yourself, pass `-jwt-secret` with at least 32 bytes, e.g. from `openssl rand -base64 32`. Several instances sharing one
database need the same secret.

To run it in Docker:

```sh
docker build -t tileserve-go .
docker run -p 8085:80 \
  -e DATABASE_URL="postgres://user:pass@db:5432/tileserve?sslmode=disable" \
  -v /path/to/data:/data tileserve-go
```

`tileserve-go status -port <port>` checks whether a local server is up.

For development, `make` lists the common targets (`build`, `ui`, `test`, `lint`, `check`, ...). The Go targets create an
empty `frontend/dist` placeholder when there is no UI build yet, so Go-only work doesn't need Node.

## Configuration

You can set every option as a flag or as an environment variable. `DATABASE_URL` and the four OpenID Connect login
options are required.

| Flag | Env | Purpose |
| --- | --- | --- |
| `-jwt-secret` | `JWT_SECRET` | Secret for signing login tokens, at least 32 bytes. If unset, one is generated in the keys directory |
| `-db-dsn` | `DATABASE_URL` | Postgres connection string |
| `-data-root` | `DATA_ROOT` | Directory for tile files and archives |
| `-keys-dir` | `KEYS_DIR` | This server's key pair and UUID (used for sync) and its generated login token secret |
| `-port` | `PORT` | Listen port (default `80`) |
| `-instance-name` | `INSTANCE_NAME` | Display name shown in the UI |
| `-anonymous-disabled` | `ANONYMOUS_DISABLED` | Turn off anonymous tile access server-wide |
| `-anonymous-allowed-subnets` | `ANONYMOUS_ALLOWED_SUBNETS` | CIDRs allowed to fetch tiles anonymously |
| `-trusted-proxies` | `TRUSTED_PROXIES` | Reverse proxies whose `X-Forwarded-For` header is trusted for the client IP (request log, anonymous subnets) |
| `-cors-allowed-origins` | `CORS_ALLOWED_ORIGINS` | Origins allowed to call the API cross-site |
| `-log-format` | `LOG_FORMAT` | Log output format: `text` (default) or `json` |
| `-log-level` | `LOG_LEVEL` | Minimum log level: `debug`, `info` (default), `warn` or `error` |
| `-archive-file-mode`, `-archive-dir-mode` | `ARCHIVE_FILE_MODE`, `ARCHIVE_DIR_MODE` | Permissions of the pre-built version archives |
| `-oidc-issuer-url`, `-oidc-client-id`, `-oidc-client-secret`, `-oidc-redirect-url` | `OIDC_*` | OpenID Connect login, required (set all four) |
| `-oidc-access-token-audience`, `-oidc-access-token-issuers` | `OIDC_ACCESS_TOKEN_*` | Accept OIDC access tokens as bearer tokens |
| `-oidc-admin-group` | `OIDC_ADMIN_GROUP` | `groups` claim value whose members are admins |
| `-session-max-lifetime` | `SESSION_MAX_LIFETIME` | How long a login session lasts at most from sign-in, however often it is refreshed (default `168h`) |
| `-session-idle-timeout` | `SESSION_IDLE_TIMEOUT` | How long a login session survives without being refreshed (default `24h`, at most the max lifetime) |
| `-sync-allow-http` | `SYNC_ALLOW_HTTP` | Allow sync remotes with a plain `http://` base URL (by default only `https://`) |
| `-address-server-url` | `ADDRESS_SERVER_URL` | Base URL of an [TMD-Address](https://github.com/Nils-witt/TMD-Address) instance. Enables address autocompletion in the geo object forms and the per-map address sync switch; empty (the default) disables both, unless service discovery finds the address server |
| `-address-server-token` | `ADDRESS_SERVER_TOKEN` | API token (`asv_…`) used on the address server; required with `-address-server-url` |
| `-address-server-allow-http` | `ADDRESS_SERVER_ALLOW_HTTP` | Allow a plain `http://` address server URL (by default only `https://`) |
| `-address-sync-interval` | `ADDRESS_SYNC_INTERVAL` | How often every map with address sync on is pushed in full (default `15m`, at least `1m`); changes are also pushed as they happen |
| `-amqp-url` | `AMQP_URL` | RabbitMQ `amqp://user:pass@host:5672/vhost` (or `amqps://`) sharing OIDC back-channel logouts with the other services (the API, address-serv). The logouts this server receives are published, and the ones they receive applied here. Empty: logouts stay on this server |
| `-amqp-logout-exchange` | `AMQP_LOGOUT_EXCHANGE` | Fanout exchange every service publishes its logouts to (default `oidc.logout`); the same everywhere |
| `-amqp-logout-queue` | `AMQP_LOGOUT_QUEUE` | This server's durable queue on that exchange, shared by its replicas (default `oidc.logout.tiles`) |
| `-service-discovery-secret` | `SERVICE_DISCOVERY_SECRET` | Secret shared by the TMD services (at least 32 bytes). With `-amqp-url`, this server announces itself on the RabbitMQ topic exchange `tmd.services` and, unless `-address-server-url` is set, finds address-serv there and gets an API token from it automatically (renewed at half its lifetime and after a 401). Messages not signed with the secret are ignored. Empty (the default): off |
| `-service-url` | `SERVICE_URL` | Base URL the other services reach this server at, e.g. `http://tiles:80`; announced, required with `-service-discovery-secret` |
| `-service-announce-interval` | `SERVICE_ANNOUNCE_INTERVAL` | How often this server announces itself (default `1m`) |
| `-oidc-logout-retention` | `OIDC_LOGOUT_RETENTION` | How long a back-channel logout is remembered (default `24h`); longer than the provider's access tokens live |
| `-audit-log-retention` | `AUDIT_LOG_RETENTION` | How long audit log entries are kept (default `8760h`, 365 days; `0` keeps them forever) |

Run `tileserve-go -h` to see the details of each option.

## Production deployment

The Quick start and `compose.yaml` are for local development: plain HTTP, a database without TLS and example
passwords. For a real deployment, also take care of the following.

### TLS and the reverse proxy

tileserve-go speaks plain HTTP only. Put it behind a reverse proxy that terminates TLS, and don't expose its port
anywhere else: every request carries bearer tokens, and the OIDC callback hands a fresh token pair to the browser.

- Serve everything over HTTPS, and redirect HTTP to HTTPS at the proxy.
- Have the proxy set `X-Forwarded-Proto: https`. The server sends `Strict-Transport-Security` and marks the OIDC
  sign-in cookies `Secure` only when it sees HTTPS, directly or through that header.
- Have the proxy set `X-Forwarded-For`, and pass its address to `-trusted-proxies`, so the request log and
  `-anonymous-allowed-subnets` see the real client IP. Without `-trusted-proxies` the header is ignored.
- Register an `https://` `-oidc-redirect-url` with your provider.
- Allow uploads up to 1 GiB (`client_max_body_size 1g` in nginx), and pass WebSocket upgrades through for `/ws`.

The nginx example under [Rate limiting](#rate-limiting) shows these settings.

### Rate limiting

tileserve-go doesn't limit how often a client may call it. Run it behind a reverse proxy that does, so that clients
can't flood it with requests or scrape anonymously shared maps without limit. Every request with a token costs
database lookups. Limit by client IP, and be strictest on the endpoints that need no token:

- `/refresh`, `/login/oidc` and `/login/oidc/callback`: a few requests per minute per IP is plenty
- `/mcp`: AI agents make bursts of calls, so give it a moderate limit
- everything else, tiles included: opening a map loads hundreds of tiles at once, so allow a large burst

Failed sign-in attempts are handled by your OpenID Connect provider. Configure lockout or throttling there.

A starting point for nginx; tune the rates to your traffic:

```nginx
limit_req_zone $binary_remote_addr zone=tileserve_auth:10m rate=30r/m;
limit_req_zone $binary_remote_addr zone=tileserve_mcp:10m rate=10r/s;
limit_req_zone $binary_remote_addr zone=tileserve_api:10m rate=50r/s;
limit_req_status 429;

map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}

server {
    # listen, server_name and TLS settings go here.

    client_max_body_size 1g; # the upload limit

    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $connection_upgrade;

    location ~ ^/(refresh|login/oidc|login/oidc/callback)$ {
        limit_req zone=tileserve_auth burst=10 nodelay;
        proxy_pass http://tileserve:80;
    }

    location = /mcp {
        limit_req zone=tileserve_mcp burst=50 nodelay;
        proxy_pass http://tileserve:80;
    }

    location = /ws {
        limit_req zone=tileserve_auth burst=10 nodelay;
        proxy_pass http://tileserve:80;
        proxy_read_timeout 1h;
    }

    location / {
        limit_req zone=tileserve_api burst=500 nodelay;
        proxy_pass http://tileserve:80;
    }
}
```

Set `-trusted-proxies` to the proxy's address so the request log shows the real client IP.

### Database

- Connect over TLS and verify the server, e.g.
  `postgres://tileserve:...@db.example.com:5432/tileserve?sslmode=verify-full&sslrootcert=/etc/ssl/db-ca.pem`.
  `sslmode=disable` is only for a database on the same host or a private container network.
- Give tileserve-go its own database and user. It creates and migrates its tables at every start, so the user needs
  to own that database. It needs no superuser rights.
- Instances sharing one database must share `-jwt-secret` (or the keys directory).

### Secrets and keys

- Pass secrets (`DATABASE_URL`, `OIDC_CLIENT_SECRET`, `JWT_SECRET`) through the environment or your orchestrator's
  secret store, not on the command line, where other local users can see them in the process list.
- `<keys-dir>` holds this server's identity: `server.key` (its private key, which sync remotes trust),
  `server.pub`, `server.uuid` and the generated `jwt.secret`. Only the server's user should be able to read it,
  so keep it outside `<data-root>`.

### Backup and restore

A complete backup has three parts:

| Part | Contents | If it is lost |
| --- | --- | --- |
| Postgres | Maps, versions, layers, geo objects, users, groups, permissions, API keys, sync remotes, audit log | Everything but the tile files |
| `<data-root>` | Each version's tiles and `index.json` under `<map uuid>/<version>/`, and the archives under `archives/` | The tiles. The archives and indexes are rebuilt at startup, so they can be left out of a backup |
| `<keys-dir>` | `server.key`, `server.pub`, `server.uuid`, `jwt.secret` | A new `jwt.secret` signs everyone out. A new key or UUID has to be registered again on every sync remote |

Back up the database (e.g. `pg_dump -Fc`) and `<data-root>` at the same time. The easiest way to do that is to stop
the server, or to take a snapshot of the volumes. If an upload or deletion runs between the two copies, a restore
may have versions without files or files without versions. Restore all three parts together, and test a restore
from time to time.

## Upgrading from password login

Password login, the seeded `admin` account and `-seed-username`/`-seed-password` are gone; remove those options, since
unknown flags stop the server from starting. On every start, the server deletes the local accounts (those without an
OpenID Connect identity, apart from the internal `sync` account) and drops the stored password hashes. The maps a local
account owns go to the oldest OpenID Connect admin first. Everything else it held is deleted with it: its map
permissions, group memberships, API keys and API and MCP tokens. If you need any of that, move it to an OpenID Connect
account before upgrading. If no OpenID Connect admin exists yet, local accounts that own maps are kept and logged at
startup; sign in as an admin and restart to finish. A leftover `<keys-dir>/initial-admin-password` file can be deleted.

## License

Copyright (C) 2026 Nils Witt

This program is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation, version 3 of the License.

This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for more details.

You should have received a copy of the GNU General Public License along with this program. If not, see <https://www.gnu.org/licenses/>. The full text is in [LICENSE](LICENSE) and [COPYING](COPYING).
