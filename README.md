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
    and back-channel logout
  - OIDC access tokens sent directly as bearer tokens
  - RS256-signed API keys, which can be limited to certain maps and versions
- **Sync between instances.** One server can mirror maps, versions, layers and geo objects from other tileserve-go
  servers. Mirrored maps are read-only.
- **Realtime updates.** The `/ws` WebSocket pushes change notices, filtered by permission, so clients can refresh
  without polling.
- **MCP server.** `/mcp` lets AI agents read and edit maps, layers and geo objects. They use per-user MCP tokens,
  each limited to the grants it was created with.
- **Audit log.** The server records every mutation, and admins can view the log in the UI.
- **Web UI.** A React app at `/ui/` covers maps (with a preview), users, groups, API keys, sync remotes and
  the audit log.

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

`compose.yaml` provides a matching Postgres. OpenID Connect is the only way to sign in, so the server refuses to start
without the four `-oidc-*` login options. Each account is created on its first login, with no permissions. To get a
first admin, set `-oidc-admin-group` to a `groups` claim value: its members become admins at their next login. Then
open http://localhost:8085/ui/ and sign in.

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

Run `tileserve-go -h` to see the details of each option.

## Upgrading from password login

Password login, the seeded `admin` account and `-seed-username`/`-seed-password` are gone; remove those options, since
unknown flags stop the server from starting. On the first start after upgrading, the server deletes every local
account (one without an OpenID Connect identity), together with its login sessions, API keys, MCP tokens, map
permissions and group memberships. Maps owned by local accounts are handed to the oldest OpenID Connect admin first;
if there is none, the server refuses to start, so sign in once as an admin via OpenID Connect (see
`-oidc-admin-group`) before upgrading. Before upgrading, also:

- register the API keys of scripts and of other tileserve-go servers that sync from this one under an OpenID Connect
  account, since those under local accounts are deleted
- grant OpenID Connect accounts or groups the map permissions local accounts had

A leftover `<keys-dir>/initial-admin-password` file can be deleted.
