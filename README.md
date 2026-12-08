# TMD tile server (tmd-tiles)

A self-hosted server for versioned map tile pyramids. Upload a zip of `z/x/y.png` tiles, and the tile server stores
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
- **Sync between instances.** One server can mirror maps, versions, layers and geo objects from other tile server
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

## Dependencies

| Dependency | Required | Used for |
| --- | --- | --- |
| PostgreSQL | yes | Maps, versions, layers, geo objects, users, permissions, audit log |
| Disk (`-data-root`, `-keys-dir`) | yes | Tile files and archives; the server's key pair, UUID and login token secret |
| OpenID Connect provider (e.g. Authentik) | yes | The only way to sign in; optionally access tokens of other apps |
| RabbitMQ | no | Back-channel logouts shared with the other TMD services, service discovery |
| [TMD-Address](https://github.com/Nils-witt/TMD-Address) (address-serv) | no | Address suggestions in the geo object forms and the per-map address sync |
| Other tile server instances | no | Sync remotes |

In the TMD stack, Universam's SPA ([TMD-SPA](https://github.com/Nils-witt/TMD-SPA)) loads its map overlays from this
server with its own OIDC access tokens. A reverse proxy in front of it is expected in production, see
[docs/REVERSE-PROXY.md](docs/REVERSE-PROXY.md).

## Quick start

The UI is embedded with `go:embed`, so build it before building the Go binary:

```sh
npm --prefix frontend ci && npm --prefix frontend run build
go run ./cmd/tiles \
  -db-dsn "postgres://user:pass@localhost:5432/tiles?sslmode=disable" \
  -data-root ./data -port 8085 \
  -oidc-issuer-url https://idp.example.com/realms/main \
  -oidc-client-id tiles -oidc-client-secret "$OIDC_CLIENT_SECRET" \
  -oidc-redirect-url http://localhost:8085/login/oidc/callback \
  -oidc-admin-group tmd-admins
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
docker build -t tmd-tiles .
docker run -p 8085:80 \
  -e DATABASE_URL="postgres://user:pass@db:5432/tiles?sslmode=disable" \
  -v /path/to/data:/data tmd-tiles
```

`tiles healthcheck` checks whether the local server on `PORT` is up (`GET /health`); it is the image's `HEALTHCHECK`.
The server also serves `/ready` (it reaches its database) and `/api/status` (version, commit, build time, instance),
both from tmd-kit and without a token.

For development, see [Development](#development).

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
| `-log-format` | `LOG_FORMAT` | Log output format: `json` (default) or `text` |
| `-log-level` | `LOG_LEVEL` | Minimum log level: `debug`, `info` (default), `warn` or `error` |
| `-archive-file-mode`, `-archive-dir-mode` | `ARCHIVE_FILE_MODE`, `ARCHIVE_DIR_MODE` | Permissions of the pre-built version archives |
| `-oidc-issuer-url`, `-oidc-client-id`, `-oidc-client-secret`, `-oidc-redirect-url` | `OIDC_*` | OpenID Connect login, required (set all four) |
| `-oidc-access-token-audience`, `-oidc-access-token-issuers` | `OIDC_ACCESS_TOKEN_*` | Accept OIDC access tokens as bearer tokens: those of the login provider and of the listed issuers, for the one audience given |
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

Run `tiles -h` to see the details of each option.

## Production deployment

The Quick start and `compose.yaml` are for local development: plain HTTP, a database without TLS and example
passwords. For a real deployment, also take care of the following.

### Reverse proxy and rate limiting

The tile server speaks plain HTTP only and doesn't limit how often a client may call it. Run it behind a reverse proxy
that terminates TLS, sets `X-Forwarded-Proto` and `X-Forwarded-For` (with `-trusted-proxies` set to its address),
allows 1 GiB uploads, passes WebSocket upgrades on `/ws` and rate limits by client IP. The details and an nginx
example are in [docs/REVERSE-PROXY.md](docs/REVERSE-PROXY.md).

### Database

- Connect over TLS and verify the server, e.g.
  `postgres://tiles:...@db.example.com:5432/tiles?sslmode=verify-full&sslrootcert=/etc/ssl/db-ca.pem`.
  `sslmode=disable` is only for a database on the same host or a private container network.
- Give the tile server its own database and user. It creates and migrates its tables at every start, so the user needs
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

## Development

```sh
make help              # list the targets
make ui                # build the embedded UI into frontend/dist
make build             # bin/tiles, with whatever is in frontend/dist
make run ARGS="..."    # go run ./cmd/tiles with flags
make test              # tests with -race -shuffle=on (store DB tests need TEST_DATABASE_URL, skipped otherwise)
make cover             # coverage profile, report only
make lint              # golangci-lint v2 (.golangci.yaml, the shared TMD config) and oxlint for the UI
make fmt               # format Go and UI; make fmt-check fails on unformatted files
make vuln              # govulncheck
make check             # lint, vuln and test: what CI runs
make docker            # build the container image
make hooks             # enable the git pre-commit hook (once per clone)
```

The Go targets create an empty `frontend/dist` placeholder when there is no UI build yet, so Go-only work doesn't need
Node. The store DB tests write data and never clean up, so point `TEST_DATABASE_URL` at a throwaway Postgres.

### Pre-commit hook

`make hooks` points git at the versioned hooks in [`.githooks/`](.githooks/pre-commit). On every commit the hook checks
the staged files:

| Check | What it does |
|---|---|
| Hygiene | trailing whitespace and conflict markers, missing final newline, files over 1 MiB, YAML syntax (`tools/yamlcheck`) |
| Secrets | rejects `.env*` (except `.env.example`) and key files. Uses [gitleaks](https://github.com/gitleaks/gitleaks) if installed, otherwise built-in patterns |
| Go (only when Go files changed) | `go mod tidy -diff`, `golangci-lint fmt --diff`, `golangci-lint run`, `go test -short ./...` |
| UI (only when `frontend/` changed) | oxlint, and Prettier on the staged UI files |

Run the checks without committing via `./.githooks/pre-commit`, and skip them once with `git commit --no-verify`.

### CI

CI runs the Go tests, golangci-lint, govulncheck, the UI's format check, lint and build, and CodeQL. It also compares
the shared section of `CLAUDE.md` with the TMD root's copy. The TMD repository is private, so the check reads it with
the Actions secret `TMD_ROOT_TOKEN`, a fine-grained token that can only read Nils-witt/TMD's contents. Dependabot runs
get no Actions secrets and skip the comparison.

## Releasing

Push a `v*` tag (for example `v1.4.0`). The Docker workflow builds the image, scans it with Trivy (fixable HIGH and
CRITICAL findings stop it) and pushes it to `ghcr.io/nils-witt/tmd-tiles` with the semver tags and `latest`. Pushes to
`main` publish the `main` tag. The Release workflow runs GoReleaser, which attaches the `tiles` binaries (project `tmd-tiles`) for
Linux, macOS and Windows to a GitHub release.

## License

Copyright (C) 2026 Nils Witt

This program is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation, version 3 of the License.

This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for more details.

You should have received a copy of the GNU General Public License along with this program. If not, see <https://www.gnu.org/licenses/>. The full text is in [LICENSE](LICENSE) and [COPYING](COPYING).
