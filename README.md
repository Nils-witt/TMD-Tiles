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
- **Audit log.** The server records every mutation, plus account changes made at sign-in and reused refresh tokens.
  Admins can view the log in the UI, and entries are kept for a configurable time.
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
| `-session-max-lifetime` | `SESSION_MAX_LIFETIME` | How long a login session lasts at most from sign-in, however often it is refreshed (default `168h`) |
| `-session-idle-timeout` | `SESSION_IDLE_TIMEOUT` | How long a login session survives without being refreshed (default `24h`, at most the max lifetime) |
| `-sync-allow-http` | `SYNC_ALLOW_HTTP` | Allow sync remotes with a plain `http://` base URL (by default only `https://`) |
| `-audit-log-retention` | `AUDIT_LOG_RETENTION` | How long audit log entries are kept (default `8760h`, 365 days; `0` keeps them forever) |

Run `tileserve-go -h` to see the details of each option.

## Rate limiting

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

## Upgrading from password login

Password login, the seeded `admin` account and `-seed-username`/`-seed-password` are gone; remove those options, since
unknown flags stop the server from starting. On the first start after upgrading, the server signs out every local
account (one without an OpenID Connect identity) and drops the stored password hashes. The accounts themselves stay,
with their maps, permissions, API keys and MCP tokens, so nothing is lost, but they can no longer sign in. Local
accounts will be removed entirely in a future version: the server logs them at startup, and the UI shows admins a
warning listing them. Move their maps (transfer ownership), map and group permissions, API keys and MCP tokens to
OpenID Connect accounts, then delete them. A leftover `<keys-dir>/initial-admin-password` file can be deleted.
