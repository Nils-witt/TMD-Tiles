# TMD-Tiles

`tmd-tiles`, the TMD stack's tile server, is a self-hosted server for versioned map tile pyramids. Upload a zip of `z/x/y.png` tiles, and the server stores each upload as a new version, serves the tiles over HTTP and lets you attach geo objects and GeoJSON layers to each version. A web UI is built into the binary, and the data lives in PostgreSQL.

The REST API is documented in [`openapi.yaml`](https://github.com/Nils-witt/TMD-Tiles/blob/main/internal/delivery/http/docs/openapi.yaml), and a running server serves it at `/openapi.yaml`. To report a vulnerability, see [SECURITY.md](https://github.com/Nils-witt/TMD-Tiles/blob/main/SECURITY.md).

## Features

- **Versioned maps.** Every upload becomes a new numbered version with its own history. You can address a version by number, by `current` or by a named alias such as `stable`. The server indexes and computes the bounds of each version, and builds a downloadable archive for it. Maps can be copied with all their content. Large archives can be uploaded in resumable chunks ([Maps and versions](user/maps.md)).
- **Geo objects and layers.** You can attach named points with an address (geo objects, in colourable groups) and any number of GeoJSON layers to a map version.
- **Fine-grained access control.** Permission flags per user and per group, and grants on a single map. Maps are private by default. Older versions can be hidden from viewers. A map can serve its tiles anonymously, and you can disable that server-wide or limit it to certain subnets ([Users, groups and permissions](runtime/README.md)).
- **Several ways to authenticate:** OpenID Connect (the only way to sign in), access tokens of other applications' issuers (full access or read-only), RS256-signed API keys limited to certain maps and versions, and long-lived API tokens (`tmd_tiles_api_…`) from tmd-kit ([API, tokens and MCP](user/api.md)).
- **Sync between instances.** One server can mirror maps, versions, layers and geo objects from other tile servers. Mirrored maps are read-only ([Sync between instances](runtime/sync.md)).
- **Address server integration.** With a [TMD-Address](https://github.com/Nils-witt/TMD-Address) instance configured or found by service discovery, the geo object forms suggest addresses as you type and can look up the address nearest to a position. A per-map switch pushes the current version's geo objects there ([Address server](runtime/address-server.md)).
- **Realtime updates.** The `/ws` WebSocket pushes change notices, filtered by permission, so clients can refresh without polling.
- **MCP server.** `/mcp` lets AI agents read and edit maps, layers and geo objects with per-user MCP tokens (`tmd_tiles_mcp_…`), each limited to its scopes and never more than its owner may.
- **Audit log.** The server records every mutation, plus the account changes that follow the provider. Admins can view the log in the UI, and entries are kept for a configurable time.
- **Web UI.** A React app at `/ui/` covers maps (with a preview), users, groups, API keys, API and MCP tokens, sync remotes and the audit log ([Web UI](user/README.md)).
- **The TMD runtime interface.** Port 8080 (`HTTP_ADDR`), `GET /health`, `GET /ready` and `GET /api/status` without a token, the `tiles healthcheck` subcommand, JSON logs (`LOG_FORMAT`, `LOG_LEVEL`), and service discovery over RabbitMQ.

## How these docs are organized

| Section | What it covers |
|---|---|
| **External components** | What runs next to the server: PostgreSQL, the OpenID provider, RabbitMQ, address-serv, the reverse proxy |
| **Configuration** | What is set when the server starts: environment variables, the database, secrets and keys |
| **Runtime configuration** | What admins change in the UI while it runs: permissions and grants, anonymous access, sync remotes, the address sync |
| **User guide** | The web UI, maps and versions, and the API for clients and scripts |
| **Operations** | Docker, backups, upgrading from tileserve-go |
| **Development** | Make targets, checks, the architecture, releasing |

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

`compose.yaml` provides a matching PostgreSQL. The example connection strings use `sslmode=disable`, which only suits a local database; see [Database, secrets and keys](configuration/database.md). OpenID Connect is the only way to sign in, so the server refuses to start without `OIDC_ISSUER` and `OIDC_CLIENT_ID`, and it reaches the provider at startup. Each account is created the first time its access token is used, with no permissions. To get a first admin, set `ADMIN_GROUP` to a groups claim value: its members become admins with their next token. Then [set up the provider](external/oidc-provider.md), open http://localhost:8085/ui/ and sign in.
