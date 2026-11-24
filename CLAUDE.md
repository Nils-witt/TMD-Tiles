# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A Go HTTP server (module `nilswitt.dev/tileserve-go`) that manages maps with versioned tile-pyramid uploads, geo objects and GeoJSON layers behind JWT auth, backed by Postgres (via GORM). A Vite + React + MUI SPA in `frontend/` is embedded into the binary with `go:embed` and served at `/ui/` and `/login`.

## Commands

`frontend/dist` must exist before any Go command will compile (`frontend/embed.go` embeds it). For Go-only work, a placeholder is enough, as CI does: `mkdir -p frontend/dist && touch frontend/dist/.gitkeep`. For the real UI: `npm --prefix frontend ci && npm --prefix frontend run build`. The `Makefile` wraps all of this: every Go target creates the placeholder if it's missing, `make ui` builds the real UI, `make check` runs lint, govulncheck and tests, and `make` lists the targets.

- Build: `go build ./cmd/tileserve-go`
- Run: `go run ./cmd/tileserve-go -db-dsn "postgres://user:pass@localhost:5432/db?sslmode=disable" -data-root ./data` plus the four required `-oidc-*` login flags (`compose.yaml` has a matching Postgres). Every flag also has an env var (`DATABASE_URL`, `JWT_SECRET`, `OIDC_*`, `TRUSTED_PROXIES`, ...); see `main()` in `cmd/tileserve-go/main.go`.
- Test: `go test ./...`. Single test: `go test ./internal/auth/oidc -run TestAccessTokenAuthenticatorRejects`
- DB integration tests in `internal/store` skip unless `TEST_DATABASE_URL` points at a **throwaway** Postgres (they write data and never clean up), e.g. `TEST_DATABASE_URL="postgres://u:p@localhost:55432/t?sslmode=disable" go test -race ./internal/store/`
- Lint: `golangci-lint run ./...` (v2 config in `.golangci.yml`). The Husky pre-commit hook runs this plus `govulncheck ./...`, and CI runs both too. The config is strict: `funlen` (80 statements), `nestif`, `goconst`, `wsl_v5`, `godot`, `paralleltest`, `gosec`. When a function grows past `funlen`, split it into a helper instead of suppressing the finding. Any `//nolint` must name the linter and give a reason (`nolintlint` enforces this).
- Format: `golangci-lint fmt` (gofumpt)
- Frontend: `npm --prefix frontend run dev | build | lint (oxlint) | format`

## Architecture

The full write-up, covering startup order, the upload and sync flows, and how changes propagate, is in `Architecture.md`. Here is the short version:

**Wiring.** `cmd/tileserve-go/main.go` parses flags into `ApplicationConfig`, opens and migrates the store, starts the sync manager, builds the authenticators, and hands everything to `router.New`. `internal/router` registers every route on a Gin engine (split across `register*Routes` methods for `funlen`) and wraps it in CORS. Handlers stay plain `http.Handler`s that read `r.PathValue` (the MCP server calls them in-process), so register them through the `routeGroup` helpers in `internal/router/gin.go`, not with `gin.Context` handlers. Auth comes from the group a route is in: `r.authed` (`guardAuth`, token required), `r.admin` (`guardAuth` plus `adminOnly`) or `r.public` (no guard; tile files wrap their handler in `checkAuth`, optional token). Gin can't put a catch-all next to the literal `/maps/{id}/version/{version}/<sub-resource>` routes, so deeper tile files reach the `NoRoute` fallback (`tileOrSPA`) instead. `internal/router/route_precedence_test.go` locks this in, so keep it in sync when adding routes under that path.

**Packages (`internal/`):**
- `store`: all persistence. `Migrate` runs on every startup and must stay idempotent. It does GORM `AutoMigrate`, then raw SQL for what struct tags can't express: the `foreignKeys` list, the `secondaryIndexes` (partial unique indexes use `''` as the "not linked" sentinel), `columnDefaults`, `droppedColumns` and `droppedIndexes`, plus data fix-ups such as `mergeDuplicateOIDCSubjects`. There is no migration history. Hot-path reads (maps, permissions, API keys) go through `ttlCache`, so every mutation has to invalidate the matching cache entries.
- `auth`: login and refresh handlers plus `Middleware`, which puts the username (and API-key id, if any) into the request context (`auth.UsernameFromContext`). Bearer tokens come in four kinds:
  1. Login JWTs: HS256 with the shared secret, no `kid`.
  2. API-key JWTs: RS256, signed by the client; `kid` is the API key's UUID, verified against the registered public key. The identity comes from the database, never from `sub`, and the lifetime is capped at 15 minutes.
  3. OIDC access tokens, optional (`auth/oidc/access_token.go`): chosen by the unverified `iss` claim matching a trusted issuer, then verified against that issuer's JWKS and an accepted audience.
  4. API tokens (`store/api_tokens.go`): opaque `tsapi_` secrets, tried first, stored as a SHA3-256 digest, acting with their owner's live permissions. Header or `?token=`. Like API keys they're refused on admin routes (`RequireAdmin`) and on token management (`requireInteractiveCaller`, via `auth.IsDelegatedCredential`).
- `auth/oidc` handles external login and auto-provisions accounts with no permissions. OIDC accounts are keyed by `sub` alone across all trusted issuers (unique index `idx_users_oidc_subject_unique`). Group membership is fully re-synced from the `groups` claim on login. OIDC login is the only interactive sign-in and is required at startup; there are no password logins. Every account has an OIDC subject except the internal `sync` account: `Migrate` (`deleteLocalUsers`, `store/local_users.go`) deletes any other account without one, handing its maps to the oldest OIDC admin first.
- `webserver`: HTTP handlers, one file per resource. The API contract lives in `internal/webserver/openapi.yaml` (served at `/openapi.yaml`); update it when you change the API. The map-level permission rules live in `internal/access` (`Policy`, which answers `(bool, error)` and knows nothing about HTTP; `accesstest.Store` fakes its store for tests). `webserver`'s `require*` helpers (`authz.go`, `maps.go`) only turn its answers into 403/404/500. Effective permissions merge user-level flags, group flags, per-user map grants and per-group map grants, and API keys and MCP tokens can be further limited to scoped maps (API keys also to versions).
- `webserver/auditlog`: after a successful mutation, handlers call `auditlog.Record` with a `Change` from the constructor for its entity (`auditlog.Map`, `MapLayer`, `GeoObject`, `MCPToken`, `Admin`, ...). That one value becomes both the audit log entry (with its composite `entityId`) and the WebSocket change event (`events` package, `/ws`), so the two can't drift apart. A mutation that skips `Record` sends no realtime notification.
- `sync`: `Manager` reconciles `sync_remotes` rows into one worker goroutine per remote. Workers pull maps, versions, layers and geo objects from other tileserve-go instances, authenticating as this server using its persistent key pair (`serverkey`) and UUID (`serverid`).
- `tilearchive`: extracts, indexes and copies tile archives on disk under `<data-root>/<map uuid>/<version>/`.
- `mapdata`: operations that change a map's Postgres rows and its files together (`Delete`, `DeleteVersion`), shared by the REST handlers and the sync worker. Rows go first; files that can't be removed afterwards come back as `ErrFilesLeft`, which callers log instead of failing.
- `httputil`: shared JSON decode/encode, method checks and client-IP helpers.

**Frontend (`frontend/src`):** `api/ApiClient.ts` plus TanStack Query hooks. `RealtimeConnection.ts` and `realtimeInvalidation.ts` turn `/ws` change events into query invalidations. Uses i18next. Layout conventions are in `frontend/README.md`: `pages/XxxPage.tsx` with its parts in a sibling `xxx-page/` folder, contexts next to their providers, all hooks in `hooks/`.

## Conventions

- Tests are table-driven and call `t.Parallel()` (enforced by the linter). Pure logic is split out of DB code so it can be unit-tested without Postgres.
- When adding config, add both the flag and its env var through `envOrDefault`/`envBool`, and document it in `README.md`.
- Use self documenting names for variables, functions, types, and packages. Avoid comments that just repeat the name. Use doc comments for exported items and package-level docs.
- Log with `log/slog`: a constant lower-case message plus snake_case attributes (`map_id`, `error`), never the `log` package. `main` sets the handler from `-log-format`/`-log-level`.
- Use `context.Context` for all request-scoped values, deadlines, and cancellation signals. Pass it explicitly to functions that need it.

Before any Go coding, review, debugging, troubleshooting, or setup task, load the `samber/cc-skills-golang@golang-how-to` skill first — it routes to whichever other Go skills the task needs.

## Required Go skills

The following Go skills from `samber/cc-skills-golang` MUST always be applied when working on this project. Load them at the start of every Go-related task, regardless of whether the user explicitly mentions them.

- `samber/cc-skills-golang@golang-code-style`
- `samber/cc-skills-golang@golang-data-structures`
- `samber/cc-skills-golang@golang-design-patterns`
- `samber/cc-skills-golang@golang-documentation`
- `samber/cc-skills-golang@golang-error-handling`
- `samber/cc-skills-golang@golang-modernize`
- `samber/cc-skills-golang@golang-naming`
- `samber/cc-skills-golang@golang-safety`
- `samber/cc-skills-golang@golang-security`
- `samber/cc-skills-golang@golang-testing`
- `samber/cc-skills-golang@golang-troubleshooting`
- `samber/cc-skills-golang@golang-database`
- `samber/cc-skills-golang@golang-continuous-integration`
