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
  - OpenID Connect, the only way to sign in: the web UI signs in at the provider itself (authorization code flow
    with PKCE) and sends its access tokens. Accounts are created on first use, group membership follows the
    `groups` claim, and back-channel logouts are shared with the other services over RabbitMQ
  - access tokens of other applications' issuers, with full access or read-only (GET and HEAD)
  - RS256-signed API keys, which can be limited to certain maps and versions
  - long-lived API tokens (`tmd_tiles_api_…`, from tmd-kit like the other TMD services') for scripts and map
    clients. Each belongs to a user and acts with that user's permissions, except on admin-only routes and token
    management. Users create their own on the API tokens page; members of `ADMIN_GROUP` also issue them for service
    accounts (`service:<name>`), accounts of their own that admins grant permissions like any other. A token works
    in the `Authorization: Bearer` header or as `?token=` (e.g. in tile URLs), and can expire or stay valid until
    revoked. The tokens of a user disabled in the directory are revoked (with `AMQP_URL`), and so are those of a
    deleted account
- **Sync between instances.** One server can mirror maps, versions, layers and geo objects from other tile server
  servers. Mirrored maps are read-only.
- **Address server integration.** With an [TMD-Address](https://github.com/Nils-witt/TMD-Address) instance
  configured, the geo object forms suggest addresses as you type and can look up the address nearest to a
  position. A per-map switch pushes the current version's geo
  objects there, matched to its streets by name and grouped under the map's name.
- **Realtime updates.** The `/ws` WebSocket pushes change notices, filtered by permission, so clients can refresh
  without polling.
- **MCP server.** `/mcp` lets AI agents read and edit maps, layers and geo objects. They use per-user MCP tokens
  (`tmd_tiles_mcp_…`), each limited to the scopes it was created with (`maps:read`, `layers:write`, `map:<uuid>`,
  …; `GET /api/mcp-tokens/scopes` lists them) and never more than its owner may.
- **Audit log.** The server records every mutation, plus the account changes that follow the provider (new accounts,
  group membership).
  Admins can view the log in the UI, and entries are kept for a configurable time.
- **Web UI.** A React app at `/ui/` covers maps (with a preview), users, groups, API keys, API and MCP tokens, sync
  remotes and the audit log.

The REST API is documented in [`internal/delivery/http/docs/openapi.yaml`](internal/delivery/http/docs/openapi.yaml), and a running
server serves it at `/openapi.yaml`. For how the server is put together internally, see
[`Architecture.md`](Architecture.md).

## Dependencies

| Dependency | Required | Used for |
| --- | --- | --- |
| PostgreSQL | yes | Maps, versions, layers, geo objects, users, permissions, audit log |
| Disk (`DATA_ROOT`, `KEYS_DIR`) | yes | Tile files and archives; the server's key pair and UUID |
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
DATABASE_URL="postgres://user:pass@localhost:5432/tiles?sslmode=disable" \
DATA_ROOT=./data HTTP_ADDR=:8085 \
OIDC_ISSUER=https://idp.example.com/application/o/tiles/ \
OIDC_CLIENT_ID=tiles \
ADMIN_GROUP=tmd-admins \
  go run ./cmd/tiles
```

`compose.yaml` provides a matching Postgres. The example connection strings use `sslmode=disable`, which only suits a
local database; see [Production deployment](#production-deployment). OpenID Connect is the only way to sign in, so
the server refuses to start without `OIDC_ISSUER` and `OIDC_CLIENT_ID`, and it reaches the provider at startup.
Each account is created the first time its access token is used, with no permissions. To get a first admin, set
`ADMIN_GROUP` to a `groups` claim value: its members become admins with their next token. Then open
http://localhost:8085/ui/ and sign in.

### Setting up the provider

The web UI signs in at the provider itself, so register `OIDC_CLIENT_ID` there as a **public** client (no secret)
for the authorization code flow with PKCE:

- redirect URI `<origin>/ui/callback` and post-logout redirect URI `<origin>/ui/login`, e.g.
  `http://localhost:8085/ui/callback` and `http://localhost:8085/ui/login`;
- the scopes in `OIDC_SCOPES` (default `openid profile email offline_access`); `offline_access` gets the refresh
  token the UI renews its access token with, without it the UI signs out when the access token expires;
- access tokens that are JWTs with the client ID in `aud` (or set `OIDC_AUDIENCE` to what they carry), ideally with
  the `groups` claim (`OIDC_GROUPS_CLAIM`);
- the UI's origin allowed to call the token endpoint (CORS; Authentik allows the redirect URIs' origins, Keycloak
  needs it under "Web origins");
- optionally `<origin>/login/oidc/backchannel-logout` as the back-channel logout URI.

To run it in Docker:

```sh
docker build -t tmd-tiles .
docker run -p 8085:8080 \
  -e DATABASE_URL="postgres://user:pass@db:5432/tiles?sslmode=disable" \
  -v /path/to/data:/data tmd-tiles
```

`tiles healthcheck` checks whether the local server on `HTTP_ADDR` is up (`GET /health`); it is the image's `HEALTHCHECK`.
The server also serves `/ready` (it reaches its database) and `/api/status` (version, commit, build time, instance),
both from tmd-kit and without a token.

For development, see [Development](#development).

## Configuration

The server reads its configuration from environment variables only; it takes no command-line flags. `DATABASE_URL`,
`OIDC_ISSUER` and `OIDC_CLIENT_ID` are required, and the server refuses to start when a value is missing or
invalid, naming the variable or field. For local development, copy `.env.example` to `.env`: the server (run from the
repository root) and `compose.yaml` read it, and real environment variables take precedence.

| Variable | Purpose |
| --- | --- |
| `DATABASE_URL` | Postgres connection string |
| `DATA_ROOT` | Directory for tile files and archives |
| `KEYS_DIR` | This server's key pair and UUID (used for sync) |
| `HTTP_ADDR` | Listen address, `host:port` (default `:8080`, every interface) |
| `INSTANCE_NAME` | Display name shown in the UI |
| `ANONYMOUS_DISABLED` | Turn off anonymous tile access server-wide |
| `ANONYMOUS_ALLOWED_SUBNETS` | CIDRs allowed to fetch tiles anonymously |
| `TRUSTED_PROXIES` | Reverse proxies whose `X-Forwarded-For` header is trusted for the client IP (request log, anonymous subnets) |
| `CORS_ALLOWED_ORIGINS` | Origins allowed to call the API cross-site |
| `LOG_FORMAT` | Log output format: `json` (default) or `text` |
| `LOG_LEVEL` | Minimum log level: `debug`, `info` (default), `warn` or `error` |
| `ARCHIVE_FILE_MODE`, `ARCHIVE_DIR_MODE` | Permissions of the pre-built version archives |
| `OIDC_ISSUER` | The OpenID Connect provider (issuer URL) the web UI signs in at, required |
| `OIDC_CLIENT_ID` | The public client the web UI signs in with, required. Also the audience of back-channel logout tokens |
| `OIDC_AUDIENCE` | The one audience the access tokens of `OIDC_ISSUER` and `OIDC_TRUSTED_ISSUERS` must carry (default `OIDC_CLIENT_ID`) |
| `OIDC_SCOPES` | Space-separated scopes the web UI asks for (default `openid profile email offline_access`) |
| `OIDC_GROUPS_CLAIM` | Claim the group membership and `ADMIN_GROUP` are read from (default `groups`) |
| `OIDC_TRUSTED_ISSUERS` | Comma-separated issuers of other applications whose access tokens (for `OIDC_AUDIENCE`) get full access |
| `OIDC_READONLY_ISSUERS` | Comma-separated issuers whose access tokens, for any audience, may only make GET and HEAD requests, never on admin routes or token management. In the TMD stack, Universam's (the SPA's) |
| `OIDC_DISCOVERY_TIMEOUT` | How long the discovery of every issuer at startup may take (default `15s`) |
| `ADMIN_GROUP` | Group claim value whose members are admins |
| `SYNC_ALLOW_HTTP` | Allow sync remotes with a plain `http://` base URL (by default only `https://`) |
| `ADDRESS_URL` | Base URL of an [TMD-Address](https://github.com/Nils-witt/TMD-Address) instance. Enables address autocompletion in the geo object forms and the per-map address sync switch; empty (the default) disables both, unless service discovery finds the address server |
| `ADDRESS_TOKEN` | API token (`asv_…`) used on the address server; required with `ADDRESS_URL` |
| `ADDRESS_ALLOW_HTTP` | Allow a plain `http://` address server URL, configured or found by service discovery (by default only `https://`) |
| `ADDRESS_SYNC_INTERVAL` | How often every map with address sync on is pushed in full (default `15m`, at least `1m`); changes are also pushed as they happen |
| `AMQP_URL` | RabbitMQ `amqp://user:pass@host:5672/vhost` (or `amqps://`) sharing OIDC back-channel logouts with the other services (the API, address-serv). The logouts this server receives are published, and the ones they receive applied here. It also consumes the users the API disables (fanout exchange `tmd.users`, durable queue `tmd.users.tiles`) and revokes their API and MCP tokens. Empty: logouts stay on this server, and disabled users' tokens keep working until their account is deleted here |
| `AMQP_LOGOUT_EXCHANGE` | Fanout exchange every service publishes its logouts to (default `oidc.logout`); the same everywhere |
| `AMQP_LOGOUT_QUEUE` | This server's durable queue on that exchange, shared by its replicas (default `oidc.logout.tiles`) |
| `SERVICE_DISCOVERY_SECRET` | Secret shared by the TMD services (at least 32 bytes). With `AMQP_URL`, this server announces itself on the RabbitMQ topic exchange `tmd.services` and, unless `ADDRESS_URL` is set, finds address-serv there and gets an API token from it automatically (renewed at half its lifetime and after a 401). Messages not signed with the secret are ignored. Empty (the default): off |
| `SERVICE_URL` | Base URL the other services reach this server at, e.g. `http://tiles:8080`; announced, required with `SERVICE_DISCOVERY_SECRET` |
| `SERVICE_ANNOUNCE_INTERVAL` | How often this server announces itself (default `1m`) |
| `OIDC_LOGOUT_RETENTION` | How long a back-channel logout is remembered (default `24h`); longer than the provider's access tokens live |
| `AUDIT_LOG_RETENTION` | How long audit log entries are kept (default `8760h`, 365 days; `0` keeps them forever) |

[`.env.example`](.env.example) lists every variable with its default.

## Production deployment

The Quick start and `compose.yaml` are for local development: plain HTTP, a database without TLS and example
passwords. For a real deployment, also take care of the following.

### Reverse proxy and rate limiting

The tile server speaks plain HTTP only and doesn't limit how often a client may call it. Run it behind a reverse proxy
that terminates TLS, sets `X-Forwarded-Proto` and `X-Forwarded-For` (with `TRUSTED_PROXIES` set to its address),
allows 1 GiB uploads, passes WebSocket upgrades on `/ws` and rate limits by client IP. The details and an nginx
example are in [docs/REVERSE-PROXY.md](docs/REVERSE-PROXY.md).

### Database

- Connect over TLS and verify the server, e.g.
  `postgres://tiles:...@db.example.com:5432/tiles?sslmode=verify-full&sslrootcert=/etc/ssl/db-ca.pem`.
  `sslmode=disable` is only for a database on the same host or a private container network.
- Give the tile server its own database and user. It creates and migrates its tables at every start, so the user needs
  to own that database. It needs no superuser rights.

### Secrets and keys

- Pass secrets (`DATABASE_URL`, `ADDRESS_TOKEN`, `SERVICE_DISCOVERY_SECRET`, `AMQP_URL`) through the
  environment or your orchestrator's secret store, not on the command line, where other local users can see them in
  the process list.
- `<keys-dir>` holds this server's identity: `server.key` (its private key, which sync remotes trust),
  `server.pub` and `server.uuid`. Only the server's user should be able to read it, so keep it outside
  `<data-root>`.

### Backup and restore

A complete backup has three parts:

| Part | Contents | If it is lost |
| --- | --- | --- |
| Postgres | Maps, versions, layers, geo objects, users, groups, permissions, API keys, sync remotes, audit log | Everything but the tile files |
| `<data-root>` | Each version's tiles and `index.json` under `<map uuid>/<version>/`, and the archives under `archives/` | The tiles. The archives and indexes are rebuilt at startup, so they can be left out of a backup |
| `<keys-dir>` | `server.key`, `server.pub`, `server.uuid` | A new key or UUID has to be registered again on every sync remote |

Back up the database (e.g. `pg_dump -Fc`) and `<data-root>` at the same time. The easiest way to do that is to stop
the server, or to take a snapshot of the volumes. If an upload or deletion runs between the two copies, a restore
may have versions without files or files without versions. Restore all three parts together, and test a restore
from time to time.

## Upgrading to the TMD runtime interface

The server now listens like every TMD service: on port 8080 instead of 80, configured by `HTTP_ADDR`, and its health
check is tmd-kit's `/health` only.

| Before | Now |
| --- | --- |
| `PORT` (bare port, default `80`) | `HTTP_ADDR` (`host:port`, default `:8080`); a bare port stops the server |
| `ADDRESS_SERVER_URL` | `ADDRESS_URL` |
| `ADDRESS_SERVER_TOKEN` | `ADDRESS_TOKEN` |
| `ADDRESS_SERVER_ALLOW_HTTP` | `ADDRESS_ALLOW_HTTP` |
| `GET /healthz` | `GET /health` (`/ready` and `/api/status` as before) |

The old names are not read; the server logs a warning naming those still set. Update the container's port mapping and every reverse proxy, health check and
`SERVICE_URL` that points at port 80 (e.g. `http://tiles:80` becomes `http://tiles:8080`). `/healthz` is not a route
any more: like any unknown path it now gets the web UI's page with status 200, so move probes to `/health`. The image
no longer sets `PORT`, and its `HEALTHCHECK` (`tiles healthcheck`) probes `HTTP_ADDR`.

## Upgrading to tmd-kit tokens

API and MCP tokens now come from tmd-kit, like those of the other TMD services. The old ones (`tsapi_…`, `tsmcp_…`)
are dropped at startup (migration 00003) and answer 401 from then on: every user, script, map client and AI agent
that used one needs a new token. Tokens of a user an admin issued are gone too; give such automation a service account
instead. What changed:

- API tokens are `tmd_tiles_api_…`, MCP tokens `tmd_tiles_mcp_…`. API tokens still work as `?token=`; MCP tokens only
  in the `Authorization` header, and only on `/mcp`.
- The routes are tmd-kit's: `/api/tokens`, `/api/mcp-tokens` (with `/api/mcp-tokens/scopes`) and
  `/api/service-accounts/{name}/tokens`, answering snake_case JSON and RFC 9457 problems. `/api-tokens`,
  `/mcp-tokens` and the admin routes `/users/{username}/api-tokens` and `/users/{username}/mcp-tokens` are gone.
- Managing tokens needs a sign-in with the provider with full access: no token, API key or read-only issuer's
  access token can.
- An MCP token's grants are scopes now, e.g. `maps:read`, `geo-objects:write`, `maps:create`, `map:<uuid>` or
  `maps:*`, and it needs at least one.
- Admins (members of `ADMIN_GROUP`, as the access token's groups claim says) issue API tokens for service accounts,
  not for users. A service account is an account named `service:<name>`, created without permissions the first time
  an admin opens its tokens.
- With `AMQP_URL`, the tokens of a user the API's directory sync disables are revoked.

## Upgrading to versioned migrations

The schema is now kept by versioned SQL migrations (goose, recorded in `goose_db_version`) instead of being derived
from the code at every start. The first start adopts an existing database: the baseline migration creates only what
is missing and records itself. It accepts databases that tileserve-go v7.0.0 or later has run on. An older database
stops the server with "the database predates tileserve-go v7.0.0": start v7.0.0 on it once, which applies the last of
the old fix-ups (below), then upgrade. The unused `maps.owner` column is dropped.

## Upgrading to environment-only configuration

The command-line flags are gone: the server reads only the environment variables in [Configuration](#configuration),
which have kept their names, and refuses to start when given any argument other than `healthcheck`. Move each flag to
its variable, e.g. `-db-dsn` to `DATABASE_URL`. A few values are checked more strictly than before:

- `DATABASE_URL` no longer defaults to a local placeholder; it is required.
- Booleans (`ANONYMOUS_DISABLED`, `SYNC_ALLOW_HTTP`, `ADDRESS_ALLOW_HTTP`) accept `true`/`false`, `1`/`0` and
  the like; any other value stops the server, where it used to count as false.
- `OIDC_ACCESS_TOKEN_AUDIENCE` (now `OIDC_AUDIENCE`) takes a single audience.
- `LOG_FORMAT` defaults to `json`.

## Upgrading to sign-in at the provider

The server no longer signs users in or keeps login sessions: the web UI signs in at the OpenID Connect provider
itself and sends the provider's access tokens. `/login/oidc`, `/login/oidc/callback`, `/refresh` and `/logout` are
gone, and the login session and refresh token tables are dropped at startup, so everyone signs in again once. The
server deletes the `jwt.secret` in `<keys-dir>`. `/login/oidc/backchannel-logout` stays.

At the provider, make the tile server's client public as in [Setting up the provider](#setting-up-the-provider):
no secret, redirect URI `<origin>/ui/callback` instead of `<origin>/login/oidc/callback`, post-logout redirect URI
`<origin>/ui/login`, and access tokens with the client ID in `aud`.

Then rename and remove these variables:

| Before | Now |
| --- | --- |
| `OIDC_ISSUER_URL` | `OIDC_ISSUER` |
| `OIDC_CLIENT_ID` | `OIDC_CLIENT_ID` (now a public client) |
| `OIDC_ACCESS_TOKEN_AUDIENCE` | `OIDC_AUDIENCE`, defaulting to `OIDC_CLIENT_ID` |
| `OIDC_ACCESS_TOKEN_ISSUERS` | `OIDC_TRUSTED_ISSUERS`, or `OIDC_READONLY_ISSUERS` for issuers that only read |
| `OIDC_ADMIN_GROUP` | `ADMIN_GROUP` |
| `OIDC_CLIENT_SECRET`, `OIDC_REDIRECT_URL` | removed |
| `JWT_SECRET`, `SESSION_MAX_LIFETIME`, `SESSION_IDLE_TIMEOUT` | removed |

New are `OIDC_SCOPES`, `OIDC_GROUPS_CLAIM` and `OIDC_DISCOVERY_TIMEOUT`. In the TMD stack, Universam's SPA only reads
from the tile server, so its issuer moves to `OIDC_READONLY_ISSUERS`, and the tile server no longer needs the SPA's
audience.

## Upgrading from password login

Password login, the seeded `admin` account and `-seed-username`/`-seed-password` are gone; remove those options. This
needs a start of v7.0.0 (see [Upgrading to versioned migrations](#upgrading-to-versioned-migrations)), which deletes
the local accounts (those without an OpenID Connect identity, apart from the internal `sync` account) and drops the stored password hashes. The maps a local
account owns go to the oldest OpenID Connect admin first. Everything else it held is deleted with it: its map
permissions, group memberships, API keys and API and MCP tokens. If you need any of that, move it to an OpenID Connect
account before upgrading. If no OpenID Connect admin exists yet, local accounts that own maps are kept and logged at
startup; sign in as an admin and restart v7.0.0 to finish. A leftover `<keys-dir>/initial-admin-password` file can be deleted.

## Development

```sh
make help              # list the targets
make ui                # build the embedded UI into frontend/dist
make build             # bin/tiles, with whatever is in frontend/dist
make run               # go run ./cmd/tiles, configured by the environment and .env
make test              # Go tests with -race -shuffle=on (store DB tests need TEST_DATABASE_URL, skipped otherwise), then the UI's vitest tests
make cover             # coverage profile, report only
make lint              # golangci-lint v2 (.golangci.yaml, the shared TMD config) and oxlint for the UI
make fmt               # format Go and UI; make fmt-check fails on unformatted files
make vuln              # govulncheck
make check             # lint, vuln and test: what CI runs
make docker            # build the container image
make hooks             # enable the git pre-commit hook (once per clone)
```

The Go targets create an empty `frontend/dist` placeholder when there is no UI build yet, so `build`, `run`, `cover`
and `vuln` don't need Node; `lint`, `fmt`, `fmt-check` and `test` also check the UI and install its packages first
(Node 26). The store DB tests write data and never clean up, and the migration tests create and drop databases of their
own, so point `TEST_DATABASE_URL` at a throwaway Postgres whose user may create databases.

### Pre-commit hook

`make hooks` points git at the versioned hooks in [`.githooks/`](.githooks/pre-commit). On every commit the hook checks
the staged files:

| Check | What it does |
|---|---|
| Hygiene | trailing whitespace and conflict markers, missing final newline, files over 1 MiB, YAML syntax (`tools/yamlcheck`) |
| Secrets | rejects `.env*` (except `.env.example`) and key files. Uses [gitleaks](https://github.com/gitleaks/gitleaks) if installed, otherwise built-in patterns |
| Go (only when Go files changed) | `go mod tidy -diff`, `golangci-lint fmt --diff`, `golangci-lint run`, `go test -short ./...` |
| UI (only when `frontend/` changed) | oxlint, Prettier on the staged UI files, `tsc -b` and the vitest tests |

Run the checks without committing via `./.githooks/pre-commit`, and skip them once with `git commit --no-verify`.

### CI

CI runs the Go tests, golangci-lint, govulncheck, the UI's format check, lint, tests and build, and CodeQL. It also compares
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
