# TMD-Tiles

`tmd-tiles`, the TMD stack's tile server, is a self-hosted server for versioned map tile pyramids. Upload a zip of
`z/x/y.png` tiles, and the server stores each upload as a new version, serves the tiles over HTTP and lets you attach
geo objects and GeoJSON layers to each version. A web UI is built into the binary, and the data lives in PostgreSQL.

The REST API is documented in [`internal/delivery/http/docs/openapi.yaml`](internal/delivery/http/docs/openapi.yaml),
and a running server serves it at `/openapi.yaml`. How the server is put together inside is described in
[`Architecture.md`](Architecture.md), what a reverse proxy in front of it must do in
[`docs/REVERSE-PROXY.md`](docs/REVERSE-PROXY.md), and what an upgrade from tileserve-go needs in
[`docs/UPGRADING.md`](docs/UPGRADING.md).

To report a vulnerability, see [SECURITY.md](SECURITY.md).

## Features

- **Versioned maps.** Every upload becomes a new numbered version with its own history. You can address a version
  by number, by `current` or by a named alias such as `stable`. The server indexes and computes the bounds of each
  version, and builds a downloadable archive for it. Maps can be copied with all their content. Large archives can
  be uploaded in resumable chunks (`POST /maps/{id}/uploads`); the version goes live only once the whole archive
  has arrived, and an upload not completed within 24 hours is deleted.
- **Geo objects and layers.** You can attach named points with an address (geo objects, in colourable groups) and
  any number of GeoJSON layers to a map version.
- **Fine-grained access control.** Permission flags can be set per user and per group, and access can be granted
  on a single map. Maps are private by default. Older versions can be hidden from viewers. A map can serve its
  tiles anonymously, and you can disable that server-wide or limit it to certain subnets.
- **Several ways to authenticate:**
  - OpenID Connect, the only way to sign in: the web UI signs in at the provider itself (authorization code flow
    with PKCE) and sends its access tokens. Accounts are created on first use, group membership follows the
    groups claim, and back-channel logouts are shared with the other services over RabbitMQ
  - access tokens of other applications' issuers, with full access or read-only (GET and HEAD)
  - RS256-signed API keys, which can be limited to certain maps and versions
  - long-lived API tokens (`tmd_tiles_api_…`, from tmd-kit like the other TMD services') for scripts and map
    clients. Each belongs to a user and acts with that user's permissions, except on admin-only routes and token
    management. Users create their own on the API tokens page; members of `ADMIN_GROUP` also issue them for service
    accounts (`service:<name>`), accounts of their own that admins grant permissions like any other. A token works
    in the `Authorization: Bearer` header or as `?token=` (e.g. in tile URLs), and can expire or stay valid until
    revoked. The tokens of a user disabled in the directory are revoked (with `AMQP_URL`), and so are those of a
    deleted account
- **Sync between instances.** One server can mirror maps, versions, layers and geo objects from other tile
  servers. Mirrored maps are read-only.
- **Address server integration.** With a [TMD-Address](https://github.com/Nils-witt/TMD-Address) instance
  configured or found by service discovery, the geo object forms suggest addresses as you type and can look up the
  address nearest to a position. A per-map switch pushes the current version's geo objects there, matched to its
  streets by name and grouped under the map's name.
- **Realtime updates.** The `/ws` WebSocket pushes change notices, filtered by permission, so clients can refresh
  without polling.
- **MCP server.** `/mcp` lets AI agents read and edit maps, layers and geo objects. They use per-user MCP tokens
  (`tmd_tiles_mcp_…`), each limited to the scopes it was created with (`maps:read`, `layers:write`, `map:<uuid>`,
  …; `GET /api/mcp-tokens/scopes` lists them) and never more than its owner may.
- **Audit log.** The server records every mutation, plus the account changes that follow the provider (new accounts,
  group membership). Admins can view the log in the UI, and entries are kept for a configurable time.
- **Web UI.** A React app at `/ui/` covers maps (with a preview), users, groups, API keys, API and MCP tokens, sync
  remotes and the audit log.
- **The TMD runtime interface.** Port 8080 (`HTTP_ADDR`), `GET /health`, `GET /ready` and `GET /api/status`
  without a token, the `tiles healthcheck` subcommand, JSON logs (`LOG_FORMAT`, `LOG_LEVEL`), and service discovery
  over RabbitMQ.

## Dependencies

| Dependency | Required | Used for |
| --- | --- | --- |
| PostgreSQL | yes | Maps, versions, layers, geo objects, users, permissions, tokens, audit log |
| Disk (`DATA_ROOT`, `KEYS_DIR`) | yes | Tile files and archives; the server's key pair and UUID |
| OpenID Connect provider (e.g. Authentik) | yes | The only way to sign in; optionally access tokens of other apps |
| RabbitMQ | no | Back-channel logouts shared with the other TMD services, disabled users, service discovery |
| [TMD-Address](https://github.com/Nils-witt/TMD-Address) (address-serv) | no | Address suggestions in the geo object forms and the per-map address sync |
| Other tile server instances | no | Sync remotes |

The packages every TMD service shares come from [tmd-kit](https://github.com/Nils-witt/TMD-Kit)
(`nilswitt.dev/tmd-kit`): build info, logging, the health endpoints, OIDC token verification, back-channel logouts,
static API and MCP tokens, user events and service discovery.

In the TMD stack, Universam's SPA ([TMD-SPA](https://github.com/Nils-witt/TMD-SPA)) loads its map overlays from this
server with its own OIDC access tokens, as a read-only issuer.

## Quick start

The UI is embedded with `go:embed`, so build it before building the Go binary (Node 26):

```sh
npm --prefix frontend ci && npm --prefix frontend run build
DATABASE_URL="postgres://user:pass@localhost:5432/tiles?sslmode=disable" \
DATA_ROOT=./data HTTP_ADDR=:8085 \
OIDC_ISSUER=https://idp.example.com/application/o/tiles/ \
OIDC_CLIENT_ID=tiles \
ADMIN_GROUP=tmd-admins \
  go run ./cmd/tiles
```

`compose.yaml` provides a matching PostgreSQL. The example connection strings use `sslmode=disable`, which only suits
a local database; see [Production deployment](#production-deployment). OpenID Connect is the only way to sign in, so
the server refuses to start without `OIDC_ISSUER` and `OIDC_CLIENT_ID`, and it reaches the provider at startup.
Each account is created the first time its access token is used, with no permissions. To get a first admin, set
`ADMIN_GROUP` to a groups claim value: its members become admins with their next token. Then open
http://localhost:8085/ui/ and sign in.

### Setting up the provider

The web UI signs in at the provider itself, so register `OIDC_CLIENT_ID` there as a **public** client (no secret)
for the authorization code flow with PKCE:

- redirect URI `<origin>/ui/callback` and post-logout redirect URI `<origin>/ui/login`, e.g.
  `http://localhost:8085/ui/callback` and `http://localhost:8085/ui/login`;
- the scopes in `OIDC_SCOPES` (default `openid profile email offline_access`); `offline_access` gets the refresh
  token the UI renews its access token with, without it the UI signs out when the access token expires;
- access tokens that are JWTs with the client ID in `aud` (or set `OIDC_AUDIENCE` to what they carry), ideally with
  the groups claim (`OIDC_GROUPS_CLAIM`);
- the UI's origin allowed to call the token endpoint (CORS; Authentik allows the redirect URIs' origins, Keycloak
  needs it under "Web origins");
- optionally `<origin>/login/oidc/backchannel-logout` as the back-channel logout URI.

### Docker

```sh
docker build -t tmd-tiles .
docker run -p 8085:8080 \
  -e DATABASE_URL="postgres://user:pass@db:5432/tiles?sslmode=disable" \
  -e OIDC_ISSUER=https://idp.example.com/application/o/tiles/ -e OIDC_CLIENT_ID=tiles \
  -e KEYS_DIR=/keys -v /path/to/keys:/keys \
  -v /path/to/data:/data tmd-tiles
```

Released images are at `ghcr.io/nils-witt/tmd-tiles`. The image keeps the tiles in the `/data` volume
(`DATA_ROOT=/data`) and listens on 8080. Its `HEALTHCHECK` runs `tiles healthcheck`, which checks whether the local
server on `HTTP_ADDR` is up (`GET /health`). The server also serves `/ready` (it reaches its database) and
`/api/status` (version, commit, build time, instance), both from tmd-kit and without a token.

### Production deployment

The Quick start and `compose.yaml` are for local development: plain HTTP, a database without TLS and example
passwords. For a real deployment, also take care of the following.

#### Reverse proxy and rate limiting

The tile server speaks plain HTTP only and doesn't limit how often a client may call it. Run it behind a reverse proxy
that terminates TLS, sets `X-Forwarded-Proto` and `X-Forwarded-For` (with `TRUSTED_PROXIES` set to its address),
allows 1 GiB uploads, passes WebSocket upgrades on `/ws` and rate limits by client IP. The details and an nginx
example are in [docs/REVERSE-PROXY.md](docs/REVERSE-PROXY.md).

#### Database

- Connect over TLS and verify the server, e.g.
  `postgres://tiles:...@db.example.com:5432/tiles?sslmode=verify-full&sslrootcert=/etc/ssl/db-ca.pem`.
  `sslmode=disable` is only for a database on the same host or a private container network.
- Give the tile server its own database and user. It migrates its tables at every start (goose, recorded in
  `goose_db_version`; tmd-kit's token tables in `tmd_kit_tokens_goose_db_version`), so the user needs to own that
  database. It needs no superuser rights.

#### Secrets and keys

- Pass secrets (`DATABASE_URL`, `ADDRESS_TOKEN`, `SERVICE_DISCOVERY_SECRET`, `AMQP_URL`) through the
  environment or your orchestrator's secret store, not on the command line, where other local users can see them in
  the process list.
- `<keys-dir>` holds this server's identity: `server.key` (its private key, which sync remotes trust),
  `server.pub` and `server.uuid`. Only the server's user should be able to read it, so keep it outside
  `<data-root>`. In the image, `KEYS_DIR` defaults to `/data/keys`, inside the data volume; set it to a volume of
  its own.

#### Backup and restore

A complete backup has three parts:

| Part | Contents | If it is lost |
| --- | --- | --- |
| PostgreSQL | Maps, versions, layers, geo objects, users, groups, permissions, API keys, API and MCP tokens, sync remotes, audit log | Everything but the tile files |
| `<data-root>` | Each version's tiles and `index.json` under `<map uuid>/<version>/`, and the archives under `archives/` | The tiles. The archives and indexes are rebuilt at startup, so they can be left out of a backup |
| `<keys-dir>` | `server.key`, `server.pub`, `server.uuid` | A new key or UUID has to be registered again on every sync remote |

Back up the database (e.g. `pg_dump -Fc`) and `<data-root>` at the same time. The easiest way to do that is to stop
the server, or to take a snapshot of the volumes. If an upload or deletion runs between the two copies, a restore
may have versions without files or files without versions. Restore all three parts together, and test a restore
from time to time.

## Configuration

The server reads its configuration from environment variables only; it takes no command-line flags (the one argument
it takes is the `healthcheck` subcommand). The `Config` struct in [`internal/config`](internal/config) defines them,
and the server refuses to start when a value is missing or invalid, naming the variable. For local development, copy
[`.env.example`](.env.example), which lists every variable, to `.env`: the server (run from the repository root) and
`compose.yaml` read it, and real environment variables take precedence.

| Variable | Default | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | required | PostgreSQL connection string |
| `HTTP_ADDR` | `:8080` | Listen address, `host:port`; an empty host listens on every interface |
| `DATA_ROOT` | `./data/overlays` | Directory for tile files and archives (`/data` in the image) |
| `KEYS_DIR` | `./data/keys` | This server's key pair and UUID (used for sync) |
| `INSTANCE_NAME` | – | Display name shown in the UI |
| `LOG_LEVEL` | `info` | Minimum log level: `debug`, `info`, `warn` or `error` |
| `LOG_FORMAT` | `json` | Log output format: `json` or `text` |
| `ARCHIVE_FILE_MODE` | `0600` | Permissions of the pre-built version archives, applied at startup |
| `ARCHIVE_DIR_MODE` | `0750` | Permissions of the archive directory, applied at startup |
| `ANONYMOUS_DISABLED` | off | Turn off anonymous tile access server-wide |
| `ANONYMOUS_ALLOWED_SUBNETS` | – | Comma-separated CIDRs allowed to fetch tiles anonymously; empty allows any |
| `TRUSTED_PROXIES` | – | Comma-separated CIDRs or IPs of reverse proxies whose `X-Forwarded-For` and `X-Real-IP` headers are believed for the client IP (request log, anonymous subnets); empty trusts none |
| `CORS_ALLOWED_ORIGINS` | – | Comma-separated origins allowed to call the API cross-site, `*` for any; empty turns CORS off. `/ui` is always same-origin only |
| `SYNC_ALLOW_HTTP` | off | Allow sync remotes with a plain `http://` base URL (by default only `https://`) |
| `AUDIT_LOG_RETENTION` | `8760h` | How long audit log entries are kept (365 days); `0` keeps them forever |
| `OIDC_ISSUER` | required | The OpenID Connect provider (issuer URL) the web UI signs in at |
| `OIDC_CLIENT_ID` | required | The public client the web UI signs in with. Also the audience of back-channel logout tokens |
| `OIDC_AUDIENCE` | the value of `OIDC_CLIENT_ID` | The one audience the access tokens of `OIDC_ISSUER` and `OIDC_TRUSTED_ISSUERS` must carry |
| `OIDC_SCOPES` | `openid profile email offline_access` | Space-separated scopes the web UI asks for |
| `OIDC_GROUPS_CLAIM` | `groups` | Claim the group membership and `ADMIN_GROUP` are read from |
| `OIDC_TRUSTED_ISSUERS` | – | Comma-separated issuers of other applications whose access tokens (for `OIDC_AUDIENCE`) get full access |
| `OIDC_READONLY_ISSUERS` | – | Comma-separated issuers whose access tokens, for any audience, may only make GET and HEAD requests, never on admin routes or token management. In the TMD stack, Universam's (the SPA's) |
| `OIDC_DISCOVERY_TIMEOUT` | `15s` | How long the discovery of every issuer at startup may take |
| `ADMIN_GROUP` | – | Groups claim value whose members are admins and may issue service account tokens |
| `AMQP_URL` | – | RabbitMQ `amqp://user:pass@host:5672/vhost` (or `amqps://`). Shares OIDC back-channel logouts with the other services (the API, address-serv): the logouts this server receives are published, and the ones they receive applied here. Also consumes the users the API disables (fanout exchange `tmd.users`, durable queue `tmd.users.tiles`) and revokes their API and MCP tokens. Empty: logouts stay on this server, and disabled users' tokens keep working until their account is deleted here |
| `AMQP_LOGOUT_EXCHANGE` | `oidc.logout` | Fanout exchange every service publishes its logouts to; the same everywhere |
| `AMQP_LOGOUT_QUEUE` | `oidc.logout.tiles` | This server's durable queue on that exchange, shared by its replicas |
| `OIDC_LOGOUT_RETENTION` | `24h` | How long a back-channel logout is remembered; longer than the provider's access tokens live |
| `SERVICE_DISCOVERY_SECRET` | – | Secret shared by the TMD services (at least 32 bytes). With `AMQP_URL`, this server announces itself on the topic exchange `tmd.services` and, unless `ADDRESS_URL` is set, finds address-serv there and gets an API token from it (renewed at half its lifetime and after a 401). Messages not signed with the secret are ignored. Empty: off |
| `SERVICE_URL` | – | Base URL the other services reach this server at, e.g. `http://tiles:8080`; announced, required with `SERVICE_DISCOVERY_SECRET` |
| `SERVICE_ANNOUNCE_INTERVAL` | `1m` | How often this server announces itself |
| `ADDRESS_URL` | – | Base URL of a [TMD-Address](https://github.com/Nils-witt/TMD-Address) instance. Enables address autocompletion in the geo object forms and the per-map address sync switch; empty disables both, unless service discovery finds the address server |
| `ADDRESS_TOKEN` | – | Static API token (`tmd_address_api_…`) used on the address server; required with `ADDRESS_URL` |
| `ADDRESS_ALLOW_HTTP` | off | Allow a plain `http://` address server URL, configured or found by service discovery (by default only `https://`) |
| `ADDRESS_SYNC_INTERVAL` | `15m` | How often every map with address sync on is pushed in full (at least `1m`); changes are also pushed as they happen |

The variables of earlier versions (`PORT`, `ADDRESS_SERVER_*`, `OIDC_ISSUER_URL`, `OIDC_ACCESS_TOKEN_*`,
`OIDC_ADMIN_GROUP`) are not read; the server logs a warning naming each one still set. [docs/UPGRADING.md](docs/UPGRADING.md)
lists them with everything else an upgrade from tileserve-go changes. A test (`internal/config/example_test.go`) keeps
this table and `.env.example` in step with the `Config` struct.

## Development

```sh
make help              # list the targets
make ui                # build the embedded UI into frontend/dist
make build             # bin/tiles, with whatever is in frontend/dist
make run               # go run ./cmd/tiles, configured by the environment and .env
make test              # Go tests with -race -shuffle=on, then the UI's vitest tests
make cover             # coverage profile, report only
make lint              # golangci-lint v2 (.golangci.yaml, the shared TMD config) and oxlint for the UI
make fmt               # format Go and UI; make fmt-check fails on unformatted files
make vuln              # govulncheck
make tidy              # go mod tidy
make check             # lint, vuln and test: what CI runs
./actions.sh           # the CI workflow's jobs, locally, without release or deploy (-l lists them)
make docker            # build the container image
make hooks             # enable the git pre-commit hook (once per clone)
make clean             # remove build output and coverage
```

The Go targets create an empty `frontend/dist` placeholder when there is no UI build yet, so `build`, `run`, `cover`
and `vuln` don't need Node; `lint`, `fmt`, `fmt-check` and `test` also check the UI and install its packages first
(Node 26). For the UI's dev server (`npm --prefix frontend run dev`), run the server with `HTTP_ADDR=:8085`, where it
proxies the API; see [`frontend/README.md`](frontend/README.md). [`API.http`](API.http) has example requests.

The PostgreSQL tests in `internal/infrastructure/postgres` and the router's in `internal/delivery/http` are skipped
unless `TEST_DATABASE_URL` points at a throwaway PostgreSQL. They write data and never clean up, and the migration
tests create and drop databases of their own, so its user needs `CREATEDB`. CI runs them against a PostgreSQL 17
service. `TEST_ADDRESS_URL` with
`TEST_ADDRESS_TOKEN` (a throwaway address-serv instance) turns on `addresssync`'s integration test.

The code follows the clean-architecture layout of every TMD service (`internal/domain`, `internal/usecase`,
`internal/infrastructure`, `internal/delivery/http`); [`Architecture.md`](Architecture.md) describes the packages and
[`CLAUDE.md`](CLAUDE.md) the conventions.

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

CI runs `go mod verify` and `go mod tidy -diff`, the Go build and race tests, golangci-lint and govulncheck, the UI's
format check, lint, tests and build, and CodeQL; the Docker workflow builds the image and scans it with Trivy. CI also
compares the shared section of `CLAUDE.md` with the TMD root's copy. The TMD repository is private, so the check reads
it with the Actions secret `TMD_ROOT_TOKEN`, a fine-grained token that can only read Nils-witt/TMD's contents.
Dependabot runs get no Actions secrets and skip the comparison.

## Releasing

Push a `v*` tag (for example `v1.4.0`). The Docker workflow builds the image, scans it with Trivy (fixable HIGH and
CRITICAL findings stop it) and pushes it to `ghcr.io/nils-witt/tmd-tiles` with the semver tags and `latest`. Pushes to
`main` publish the `main` tag. The Release workflow runs GoReleaser, which attaches the `tiles` binaries (project
`tmd-tiles`) for Linux, macOS and Windows to a GitHub release. Changes an operator has to act on go into
[docs/UPGRADING.md](docs/UPGRADING.md) and the release notes.

## License

Copyright (C) 2026 Nils Witt

This program is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation, version 3 of the License.

This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for more details.

You should have received a copy of the GNU General Public License along with this program. If not, see <https://www.gnu.org/licenses/>. The full text is in [LICENSE](LICENSE) and [COPYING](COPYING).
