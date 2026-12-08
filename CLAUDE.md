# TMD-Tiles (tmd-tiles)

<!-- BEGIN TMD SHARED: identical in every TMD repository's CLAUDE.md; change it in all of them at once. -->
## TMD: shared instructions

This section is the same in the CLAUDE.md of every TMD repository: the TMD root (the deployment), `kit/`, `api/`, `frontend/`, `Tiles/`, `address-serv/`, `address-collectors/` and `unitsServe/`. The project's own notes follow it.

### Required skills

- **Go** (any Go coding, review, debugging, troubleshooting or setup task): load `golang-how-to` first, which picks the other Go skills a task needs. Also load these at the start of every Go task, whether or not the task mentions them:
  `golang-code-style`, `golang-naming`, `golang-documentation`, `golang-error-handling`, `golang-safety`, `golang-security`, `golang-testing`, `golang-modernize`, `golang-design-patterns`, `golang-data-structures`, `golang-database`, `golang-troubleshooting`, `golang-continuous-integration`.
  They come from `samber/cc-skills-golang` (`<repo>:<skill>` where a repo vendors them in `.claude/skills/`, pinned by `skills-lock.json`).
- **React / TypeScript** (the SPA in `frontend/`, and the UIs embedded in the tile server, address-serv and the units server under their `frontend/`): load `vercel-react-best-practices` for any React code, and `web-design-guidelines` when building or reviewing UI.
- **Security** (a security review or audit, or a change to auth, tokens, sessions, CORS or proxy trust): load `security-audit`, in addition to `golang-security` for Go.

### The stack

| Directory             | Repository         | What                                                                             |
| --------------------- | ------------------ | -------------------------------------------------------------------------------- |
| `./` (TMD)            | TMD                | Deployment: `compose.yaml`, `.env.example`, `docs/REVERSE-PROXY.md`, `Backup.md` |
| `kit/`                | TMD-Kit            | tmd-kit: the Go packages every service shares (`nilswitt.dev/tmd-kit`)           |
| `api/`                | TMD-API            | Universam's API (Go, clean architecture, PostgreSQL)                             |
| `frontend/`           | TMD-SPA            | Universam's SPA (Vite, React 19, TypeScript)                                     |
| `Tiles/`              | TMD-Tiles          | tileserve-go: map tiles, geo objects, layers (Go + embedded React UI)            |
| `address-serv/`       | TMD-Address        | Addresses, geo objects, suggestions, collectors (Go + embedded React UI)         |
| `address-collectors/` | address-collectors | Collector executables for address-serv (Go standard library only)                |
| `unitsServe/`         | TMD-Units          | go-unit-mangement: units, FMS status, positions (Go + embedded React UI)         |

Each directory is its own Git repository with its own `main`. The TMD root does not track the others (they show as untracked there), so commit in the repository you changed. How the services depend on each other is in the TMD root's `README.md`.

### Working rules

- Commit messages carry no `Co-Authored-By` or other Claude/AI attribution trailers.
- Keep the docs true in the same change: this repository's `CLAUDE.md` (and any nested `CLAUDE.md`), `README.md`, `docs/` and the API spec it serves. A new or renamed environment variable, port or service URL also goes into the TMD root's `compose.yaml`, `.env.example` and `README.md`. A changed public path or header also goes into this repository's and the TMD root's `docs/REVERSE-PROXY.md`.
- Contracts between repositories: when you change one side, check the other.
  - Service discovery (`servicebus`, RabbitMQ topic exchange `tmd.services`), OIDC back-channel logouts (`logoutbus`, fanout exchange `oidc.logout`) and user events (`userbus`, fanout exchange `tmd.users`) live in tmd-kit, whose contract tests pin their wire formats. Services that have not adopted tmd-kit yet keep their own copies of servicebus and logoutbus: those must stay compatible with tmd-kit's.
  - Static API and MCP tokens (`tmd_<service>_<kind>_…`), their tables and routes come from tmd-kit `tokens`.
  - The SPA calls the API, address-serv (`/api/suggest/*`) and the tile server directly.
  - Collectors implement address-serv's `docs/collectors/contract.md`.
- Comments explain why. Don't restate names.
- Before reporting work as done, run the repository's lint and tests (commands below). Tests that need PostgreSQL, Redis or RabbitMQ are skipped without their environment variable (in the API, without Docker, which they start containers in). Say so when they did not run.

<!-- END TMD SHARED -->

## What this is

A Go HTTP server (module `nilswitt.dev/tmd-tiles`) that manages maps with versioned tile-pyramid uploads, geo objects and GeoJSON layers behind bearer-token auth (OIDC access tokens, API tokens, API-key JWTs), backed by Postgres (via pgx, schema by goose migrations). A Vite + React + MUI SPA in `frontend/` is embedded into the binary with `go:embed` and served at `/ui/` and `/login`; it signs in at the OIDC provider itself.

## Commands

`frontend/dist` must exist before any Go command will compile (`frontend/embed.go` embeds it). For Go-only work, a placeholder is enough, as CI does: `mkdir -p frontend/dist && touch frontend/dist/.gitkeep`. For the real UI: `npm --prefix frontend ci && npm --prefix frontend run build`. The `Makefile` wraps all of this: every Go target creates the placeholder if it's missing, `make ui` builds the real UI, `make check` runs lint, govulncheck and tests (what CI runs), `make hooks` enables the pre-commit hook in `.githooks/`, and `make` lists the targets.

- Build: `go build ./cmd/tiles`
- Run: `DATABASE_URL="postgres://user:pass@localhost:5432/db?sslmode=disable" DATA_ROOT=./data go run ./cmd/tiles` plus the required `OIDC_ISSUER` and `OIDC_CLIENT_ID` (the provider must be reachable at startup; `compose.yaml` has a matching Postgres). The server reads environment variables only, no flags: the `Config` struct in `internal/config` lists them all. It listens on `HTTP_ADDR` (default `:8080`); the UI's dev server (`npm --prefix frontend run dev`) proxies to `localhost:8085`, so set `HTTP_ADDR=:8085` alongside it.
- Test: `go test -race -shuffle=on ./...` (`make test`). Single test: `go test ./internal/infrastructure/oidc -run TestAccessTokenAuthenticatorRejects`
- DB integration tests in `internal/infrastructure/postgres` (and the router's in `internal/delivery/http`) skip unless `TEST_DATABASE_URL` points at a **throwaway** Postgres (they write data and never clean up; the migration tests create and drop databases of their own, so the user needs `CREATEDB`), e.g. `TEST_DATABASE_URL="postgres://u:p@localhost:55432/t?sslmode=disable" go test -race ./internal/infrastructure/postgres/`
- Lint: `golangci-lint run` (v2 config in `.golangci.yaml`, the shared TMD config; `make lint` also runs oxlint on the UI). The pre-commit hook (`.githooks/pre-commit`) runs it with `go mod tidy -diff`, the format check and the short tests, and CI also runs `govulncheck`. The config is strict: `funlen` (80 statements), `nestif`, `goconst`, `wsl_v5`, `godot`, `paralleltest`, `gosec`. When a function grows past `funlen`, split it into a helper instead of suppressing the finding. Any `//nolint` must name the linter and give a reason (`nolintlint` enforces this).
- Format: `golangci-lint fmt` (gofumpt)
- Frontend: `npm --prefix frontend run dev | build | lint (oxlint) | format`

## Architecture

The full write-up, covering startup order, the upload and sync flows, and how changes propagate, is in `Architecture.md`. Here is the short version:

**Wiring.** `cmd/tiles/main.go` loads `config.Config` (`internal/config`, caarlos0/env), opens and migrates the store, starts the sync manager, builds the authenticators, and hands everything to `httpdelivery.New`. `internal/delivery/http` registers every route on a Gin engine (split across `register*Routes` methods for `funlen`) and wraps it in CORS. Handlers stay plain `http.Handler`s that read `r.PathValue` (the MCP server calls them in-process), so register them through the `routeGroup` helpers in `internal/delivery/http/gin.go`, not with `gin.Context` handlers. Auth comes from the group a route is in: `r.authed` (`guardAuth`, token required), `r.admin` (`guardAuth` plus `adminOnly`) or `r.public` (no guard; tile files wrap their handler in `checkAuth`, optional token). Gin can't put a catch-all next to the literal `/maps/{id}/version/{version}/<sub-resource>` routes, so deeper tile files reach the `NoRoute` fallback (`tileOrSPA`) instead. `internal/delivery/http/route_precedence_test.go` locks this in, so keep it in sync when adding routes under that path.

**Packages (`internal/`):** the clean-architecture layout of every TMD service (api's is the model). `domain` holds the entities, sentinel errors, name and color rules and the vocabularies of change events and MCP scopes, and imports no other package of the module. `usecase` holds the business rules and their ports (`usecase/access`, `usecase/events`, `usecase/mapdata`) and imports `domain` only. `infrastructure` holds the adapters (postgres, tilearchive, kittokens, oidc, sync, addresssync), which implement those ports and never import `delivery`. `delivery/http` holds the router, the middleware, the handlers and the MCP server. Keep new code to that dependency rule: a port a use case needs goes into its package (consumer-side), and the check that an adapter implements it into the adapter (`postgres/ports.go`). The handlers still call `postgres.Store` and `tilearchive` directly, and the router's `Config` names the adapters' types: `delivery` importing `infrastructure` is the one known exception.
- `infrastructure/postgres`: all persistence, with pgx (`pgxpool`) and hand-written SQL: `queryAll`/`queryOne`/`queryColumn` scan rows by `db` struct tags, `conds` builds the WHERE clause of the list filters. `Migrate` runs on every startup and applies the goose migrations in `postgres/migrations/` (embedded, advisory-locked). `00001_baseline.sql` is the schema v7.0.0's GORM AutoMigrate left behind, idempotent so it adopts such a database (it refuses older ones); change the schema with a new numbered migration, never by editing a released one. Partial unique indexes use `''` as the "not linked" sentinel. Hot-path reads (maps, permissions, API keys) go through `ttlCache`, so every mutation has to invalidate the matching cache entries.
- `delivery/http/auth`: `Middleware`, which puts the username (and API-key id, if any) into the request context (`auth.UsernameFromContext`), and for access and static tokens a tmd-kit `auth.Principal`, which tmd-kit's token routes check. The server has no sign-in, refresh or logout routes and keeps no login sessions: the web UI signs in at the provider (oidc-client-ts, authorization code flow with PKCE, settings from `GET /ui-config`) and sends its access token. These bearer tokens work in the header or as `?token=` (the UI's `/ws` needs it). They come in three kinds:
  1. OIDC access tokens (`infrastructure/oidc/access_token.go`): chosen by the unverified `iss` claim, then verified by tmd-kit `oidcauth` against that issuer's JWKS. `OIDC_ISSUER` (the UI's) and `OIDC_TRUSTED_ISSUERS` need the one accepted audience (`OIDC_AUDIENCE`, default `OIDC_CLIENT_ID`); `OIDC_READONLY_ISSUERS` take any audience but may only GET and HEAD and count as delegated credentials (`auth.IsReadOnly`).
  2. API-key JWTs: RS256, signed by the client; `kid` is the API key's UUID, verified against the registered public key. The identity comes from the database, never from `sub`, and the lifetime is capped at 15 minutes.
  3. API tokens: tmd-kit's static `tmd_tiles_api_` tokens (`infrastructure/kittokens` resolves their owner, an OIDC subject or `service:<name>`, to the account with that `oidc_subject`), tried first, acting with their owner's live permissions. Like API keys and read-only tokens they're refused on admin routes (`RequireAdmin`, via `auth.IsDelegatedCredential`). Any other `tmd_` token gets 401.
- Tokens: tmd-kit `tokens` owns the `api_tokens`, `mcp_tokens` and `mcp_token_scopes` tables (created by `tokens.Migrate` after the store's migrations) and the routes `/api/tokens`, `/api/mcp-tokens` and `/api/service-accounts/{name}/tokens` (`delivery/http/tokens.go`), which require a full-access OIDC sign-in; the service account routes require `ADMIN_GROUP` membership, and their first use creates the `service:<name>` account without permissions. MCP tokens (`tmd_tiles_mcp_`) work only on `/mcp`, header-only, limited to scopes (`domain/mcp_scopes.go`: `maps:read`, `layers:write`, `maps:create`, `map:<uuid>`, `maps:*`, …) and capped by `kittokens.Authorizer`. With `AMQP_URL`, `cmd/tiles/tokens.go` revokes the tokens of users the API disables (`userbus`, queue `tmd.users.tiles`); `postgres.Store.DeleteUser` revokes a deleted account's.
- `infrastructure/oidc` resolves access tokens to accounts and auto-provisions them with no permissions. OIDC accounts are keyed by `sub` alone across all trusted issuers (unique index `idx_users_oidc_subject_unique`); an account keeps its username, which the UI reads from `GET /permissions/me` rather than from the ID token. Group membership is fully re-synced from the `OIDC_GROUPS_CLAIM` claim whenever an access token carries it. The OIDC provider is the only way to sign in and is required at startup; there are no password logins. Every account has an OIDC subject except the internal `sync` account (v7.0.0 deleted the local accounts that predated this).
- `delivery/http`: the HTTP layer. `handler` holds the handlers, one file per resource. The API contract lives in `internal/delivery/http/docs/openapi.yaml` (served at `/openapi.yaml`); update it when you change the API. The map-level permission rules live in `usecase/access` (`Policy`, which answers `(bool, error)` and knows nothing about HTTP; `accesstest.Store` fakes its store for tests). `handler`'s `require*` helpers (`authz.go`, `maps.go`) only turn its answers into 403/404/500. Effective permissions merge user-level flags, group flags, per-user map grants and per-group map grants, and API keys and MCP tokens can be further limited to scoped maps (API keys also to versions; MCP tokens by `map:<uuid>` scopes, `access.Principal.MCPGrants`).
- `delivery/http/handler/auditlog`: after a successful mutation, handlers call `auditlog.Record` with a `Change` from the constructor for its entity (`auditlog.Map`, `MapLayer`, `GeoObject`, `MCPToken`, `Admin`, ...); tmd-kit's token routes are recorded by `recordTokenChanges`. That one value becomes both the audit log entry (with its composite `entityId`) and the WebSocket change event (`usecase/events`, `/ws`), so the two can't drift apart. A mutation that skips `Record` sends no realtime notification.
- `infrastructure/sync`: `Manager` reconciles `sync_remotes` rows into one worker goroutine per remote. Workers pull maps, versions, layers and geo objects from other tile server instances, authenticating as this server using its persistent key pair (`serverkey`) and UUID (`serverid`).
- `infrastructure/tilearchive`: extracts, indexes and copies tile archives on disk under `<data-root>/<map uuid>/<version>/`.
- `usecase/mapdata`: operations that change a map's Postgres rows and its files together (`Delete`, `DeleteVersion`, the files through its `Files` port, which `tilearchive.DataRoot` implements), shared by the REST handlers and the sync worker. Rows go first; files that can't be removed afterwards come back as `ErrFilesLeft`, which callers log instead of failing.
- `delivery/http/httputil`: shared JSON decode/encode, method checks and client-IP helpers.

**tmd-kit.** Logging, `/health`, `/ready`, `/api/status` and the `healthcheck` subcommand, access- and logout-token verification (`oidcauth`), back-channel logouts (`logout`, `logoutbus`; `cmd/tiles/logout.go` closes the `/ws` connections of the user a logout names), static API and MCP tokens (`tokens`, `auth.Principal`), user events (`userbus`), service discovery (`servicebus`), `serverid`, `serverkey` and `buildinfo` come from `nilswitt.dev/tmd-kit`; don't add local copies.

**Frontend (`frontend/src`):** `api/ApiClient.ts` plus TanStack Query hooks. `contexts/AuthProvider.tsx` and `api/oidc.ts` sign in with oidc-client-ts (callback route `/ui/callback`, post-logout `/ui/login`, tokens in `sessionStorage`, renewal with the refresh token). The SPA's CSP (`delivery/http/spa`) lets it connect to the provider's issuer and token endpoint origins, discovered at startup. `RealtimeConnection.ts` and `realtimeInvalidation.ts` turn `/ws` change events into query invalidations. Uses i18next. Layout conventions are in `frontend/README.md`: `pages/XxxPage.tsx` with its parts in a sibling `xxx-page/` folder, contexts next to their providers, all hooks in `hooks/`.

## Conventions

- Tests are table-driven and call `t.Parallel()` (enforced by the linter). Pure logic is split out of DB code so it can be unit-tested without Postgres.
- When adding config, add a field with an `env` tag (and `envDefault`) to `internal/config`, validate it in `Config.Validate`, test it in `config_test.go`, and document it in `README.md` and the TMD root's `compose.yaml` and `.env.example` when the deployment sets it.
- Use self documenting names for variables, functions, types, and packages. Avoid comments that just repeat the name. Use doc comments for exported items and package-level docs.
- Log with `log/slog`: a constant lower-case message plus snake_case attributes (`map_id`, `error`), never the `log` package. `main` sets the handler from `LOG_FORMAT`/`LOG_LEVEL`.
- Use `context.Context` for all request-scoped values, deadlines, and cancellation signals. Pass it explicitly to functions that need it.
