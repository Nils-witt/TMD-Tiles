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
  - password login, rate-limited per client IP
  - OpenID Connect SSO with auto-provisioned accounts, group sync from the `groups` claim and back-channel logout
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
  -jwt-secret changeme \
  -db-dsn "postgres://user:pass@localhost:5432/tileserve?sslmode=disable" \
  -data-root ./data -port 8085
```

`compose.yaml` provides a matching Postgres. On first start, the server creates the account given by
`-seed-username`/`-seed-password` (default `admin`/`admin`). Open http://localhost:8085/ui/ to sign in.

To run it in Docker:

```sh
docker build -t tileserve-go .
docker run -p 8085:80 -e JWT_SECRET=changeme \
  -e DATABASE_URL="postgres://user:pass@db:5432/tileserve?sslmode=disable" \
  -v /path/to/data:/data tileserve-go
```

`tileserve-go status -port <port>` checks whether a local server is up.

For development, `make` lists the common targets (`build`, `ui`, `test`, `lint`, `check`, ...). The Go targets create an
empty `frontend/dist` placeholder when there is no UI build yet, so Go-only work doesn't need Node.

## Configuration

You can set every option as a flag or as an environment variable. Only `JWT_SECRET` and `DATABASE_URL` are required.

| Flag | Env | Purpose |
| --- | --- | --- |
| `-jwt-secret` | `JWT_SECRET` | Secret for signing login tokens |
| `-db-dsn` | `DATABASE_URL` | Postgres connection string |
| `-data-root` | `DATA_ROOT` | Directory for tile files and archives |
| `-keys-dir` | `KEYS_DIR` | This server's key pair and UUID, used for sync |
| `-port` | `PORT` | Listen port (default `80`) |
| `-instance-name` | `INSTANCE_NAME` | Display name shown in the UI |
| `-seed-username`, `-seed-password` | `SEED_USERNAME`, `SEED_PASSWORD` | Account created at startup if it doesn't exist |
| `-anonymous-disabled` | `ANONYMOUS_DISABLED` | Turn off anonymous tile access server-wide |
| `-anonymous-allowed-subnets` | `ANONYMOUS_ALLOWED_SUBNETS` | CIDRs allowed to fetch tiles anonymously |
| `-trusted-proxies` | `TRUSTED_PROXIES` | Reverse proxies whose `X-Forwarded-For` header is trusted |
| `-cors-allowed-origins` | `CORS_ALLOWED_ORIGINS` | Origins allowed to call the API cross-site |
| `-log-format` | `LOG_FORMAT` | Log output format: `text` (default) or `json` |
| `-log-level` | `LOG_LEVEL` | Minimum log level: `debug`, `info` (default), `warn` or `error` |
| `-archive-file-mode`, `-archive-dir-mode` | `ARCHIVE_FILE_MODE`, `ARCHIVE_DIR_MODE` | Permissions of the pre-built version archives |
| `-oidc-issuer-url`, `-oidc-client-id`, `-oidc-client-secret`, `-oidc-redirect-url` | `OIDC_*` | Enable SSO login (set all four) |
| `-oidc-access-token-audience`, `-oidc-access-token-issuers` | `OIDC_ACCESS_TOKEN_*` | Accept OIDC access tokens as bearer tokens |
| `-oidc-admin-group` | `OIDC_ADMIN_GROUP` | `groups` claim value whose members are admins |

Run `tileserve-go -h` to see the details of each option.
