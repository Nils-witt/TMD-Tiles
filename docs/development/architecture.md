# Architecture

The tile server (`tmd-tiles`) is a single Go binary, `tiles`. It serves an HTTP API, a WebSocket feed, an MCP endpoint and an embedded React
UI. Metadata lives in Postgres and tile files live on local disk under the data root. This document describes how
those pieces fit together. For setup and configuration, see the rest of these docs, starting with the [overview](../README.md). For the REST contract, see
[`internal/delivery/http/docs/openapi.yaml`](https://github.com/Nils-witt/TMD-Tiles/blob/main/internal/delivery/http/docs/openapi.yaml).

```mermaid
flowchart LR
    UI["React SPA<br/>(frontend/, embedded)"] -->|REST + /ws| MUX
    Agent["AI agent"] -->|/mcp| MUX
    Remote["other tile server"] -->|REST + /ws| MUX

    subgraph Binary["tiles"]
        MUX["Gin engine<br/>(internal/delivery/http)"] --> AUTH["auth.Middleware<br/>MCPTokenMiddleware"]
        AUTH --> WEB["handlers<br/>(internal/delivery/http/handler)"]
        AUTH --> MCP["mcpserver"]
        MCP -->|in-process request| WEB
        WEB --> ACCESS["access.Policy"]
        WEB --> MAPDATA["mapdata"]
        WEB --> TA["tilearchive"]
        WEB --> AUDIT["auditlog.Record"]
        AUDIT --> HUB["events.Hub"]
        HUB -->|filtered| WS["/ws subscribers"]
        SYNC["sync.Manager<br/>(worker per remote)"] --> MAPDATA
        SYNC --> TA
        SYNC --> HUB
        MAPDATA --> STORE
        WEB --> STORE["postgres.Store<br/>(pgx + ttlCache)"]
        ACCESS --> STORE
    end

    STORE --> PG[(Postgres)]
    TA --> DISK[("data root<br/>tiles + archives")]
    SYNC -->|pull| Remote
```

## Startup

`main()` in [`cmd/tiles/main.go`](https://github.com/Nils-witt/TMD-Tiles/blob/main/cmd/tiles/main.go) loads `config.Config` from the environment
([`internal/config`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/config), caarlos0/env), which validates every setting first and refuses to start on a
missing or invalid one. `run` then starts the server in this order:

1. Deletes the `jwt.secret` that earlier versions kept in `KEYS_DIR` for their login tokens. Then loads or
   creates this server's RSA key pair (`serverkey`) and UUID (`serverid`) under `KEYS_DIR`. Both identify this
   server to the remotes it syncs from.
2. Opens the store and runs `Migrate`, which applies the pending schema migrations (see [Persistence](#persistence))
   and then tmd-kit's token tables (`tokens.Migrate`), and drops the former login session and refresh token
   tables. Then gives
   admin to `ADMIN_GROUP`, if configured. The configuration requires the OIDC provider, since it is the only way to
   sign in.
3. Creates the `events.Hub` and attaches it to the store as its publisher. This has to happen before anything else
   uses the store.
   With an `INSTANCE_ROLE`, `cmd/tiles/replica.go` then opens the tmd-kit `instance` node. At a
   [read-only cache](../operations/caches.md) steps 4 and 5 are left out: it only follows the cloud.
4. Starts two backfills in the background. `tilearchive.EnsureTileIndexes` writes any missing `index.json` and
   version archives, and `handler.BackfillMapVersionBounds` computes any missing version bounds. Also starts the
   upload sweeper (`cmd/tiles/uploads.go`, see [Tile storage](#tile-storage)).
5. Starts `sync.Manager`, and the `addresssync.Syncer` if `ADDRESS_URL` is set or service discovery is to find the
   address server.
6. Discovers the OIDC provider (tmd-kit `oidcauth`, also every trusted and read-only issuer), starts the
   back-channel logouts and builds the access-token authenticator. Then builds tmd-kit's token services
   ([`internal/infrastructure/kittokens`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/infrastructure/kittokens)) and, with `AMQP_URL`, starts consuming disabled users (`userbus`,
   queue `tmd.users.tiles`), whose tokens it revokes. Then builds the SPA handler, whose Content-Security-Policy
   lets the UI connect to the provider's origins.
7. Builds the route table with `httpdelivery.New` ([`internal/delivery/http`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/delivery/http)), which also wraps it in CORS
   handling, security headers and the request log, and starts listening on `HTTP_ADDR` (`:8080`).

`httputil.SecurityHeaders` gives every response a deny-all Content-Security-Policy, `nosniff`, `X-Frame-Options: DENY`,
`Referrer-Policy: no-referrer`, `Cache-Control: no-store` and, over HTTPS, HSTS. Handlers replace what doesn't fit them:
the SPA sets a policy for the app (`connect-src` also names the provider's issuer and token endpoint origins) and
caches its fingerprinted assets, and tiles set caching that depends on whether
the request was anonymous (`tileCacheControl`).

On SIGINT or SIGTERM, the server stops the sync workers and closes the hub, which closes hijacked WebSocket
connections that `http.Server.Shutdown` would not wait for. Then it shuts down the HTTP server.

## Routing and auth

All routes are registered in [`internal/delivery/http`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/delivery/http) on a [Gin](https://github.com/gin-gonic/gin)
engine. Handlers stay plain `http.Handler`s that read `r.PathValue`, so `mcpserver` can keep calling them in-process;
the router copies Gin's path parameters into the request. The engine is set up to route like `http.ServeMux` did: it
matches on escaped path segments, never redirects, answers 405 with an `Allow` header for a known path, and answers
HEAD wherever it answers GET. Routes are registered in one of three groups:

| Group | Meaning |
| --- | --- |
| `public` | No guard. The handler decides, e.g. `checkAuth` (`auth.Middleware` with the token optional) for tile files, which may be served anonymously, or `auth.MCPTokenMiddleware` on `/mcp`, which accepts MCP tokens and nothing else |
| `authed` | `guardAuth`: `auth.Middleware` with a token required |
| `admin` | `guardAuth` plus `adminOnly` (`handler.AdminOnly`, the global `is_admin` flag) |

Gin's route tree can't hold a catch-all next to the literal sub-resources of a version (`bounds`, `geo-objects`, ...),
so only the bare `/maps/{id}/version/{version}` is a tile-file route. Deeper tile files and everything else that no
route matches reach the `NoRoute` fallback (`tileOrSPA`), which sends `/maps/{id}/version/{version}/...` to the tile
handler and every other path to the SPA. [`route_precedence_test.go`](https://github.com/Nils-witt/TMD-Tiles/blob/main/internal/delivery/http/route_precedence_test.go) locks
in that precedence.

The server has no sign-in of its own and keeps no login sessions. The web UI signs in at the OIDC provider itself
(see [Frontend](#frontend)) and sends the provider's access token like any other client.

`auth.Middleware` resolves a bearer token to a username (plus an API-key or API-token ID if there is one) and puts it
in the request context, and for access and static tokens also a tmd-kit `auth.Principal`, which tmd-kit's token
routes check. Every kind works in the `Authorization` header or as `?token=`, which a browser WebSocket and tile URLs
need. It accepts three kinds of token:

1. **OIDC access tokens.** Picked by the unverified `iss` claim and verified by tmd-kit `oidcauth` against that
   issuer's JWKS. Those of `OIDC_ISSUER` (the UI's) and `OIDC_TRUSTED_ISSUERS` must carry the accepted audience
   (`OIDC_AUDIENCE`, by default `OIDC_CLIENT_ID`), and get full access. Those of `OIDC_READONLY_ISSUERS` (the
   SPA's, in the TMD stack) may carry any audience, but may only make GET and HEAD requests (403 otherwise) and
   count as delegated credentials, so they never reach admin routes or token management. An ID token is refused.
   The token's `sub` names the account, which is created on first use with no permissions; group membership follows
   the `OIDC_GROUPS_CLAIM` claim when the token carries it. One issued before a back-channel logout of its `sub` (or
   `sid`) is refused, even from the verification cache.
2. **API-key JWTs.** RS256, signed by the client, with the API key's UUID as `kid`. The token is verified against the
   registered public key. The identity comes from the key's database row, not from `sub`, and the lifetime is capped.
   `aud` must name this server's UUID, so a token sent to one server can't be replayed against another.
3. **API tokens.** tmd-kit's static tokens, `tmd_tiles_api_…`, recognized by their prefix and tried first. tmd-kit
   `apitoken` looks them up by SHA-256 digest, uncached, so a revocation takes effect at once. A token's owner is an
   OIDC subject or `service:<name>`; `kittokens` resolves it to the account with that `oidc_subject` (a service
   account's username and subject are both `service:<name>`), and an owner without an account is refused. The
   owner's permissions are evaluated on each request, like for an access token. Any other `tmd_` token, an MCP token
   or another service's, and the opaque tokens of before tmd-kit are refused with 401.

Without a token, `auth.ProxyAuth` accepts the client certificate whose common name a proxy in `TRUSTED_PROXIES` puts in
`PROXY_AUTH_HEADER`; when it counts is up to tmd-kit's `proxyauth`, the same in every service. The bare CN, never a DN, picks the account, by username
(`postgres.Store.FindUserByCommonName`) or, with `PROXY_AUTH_MATCH=email`, by email address (`FindUserByEmail`, from the
`email` claim `infrastructure/oidc` stores), and the request has all of that account's rights; without one it gets 401.
Token management refuses it. A user disabled in the directory (`userbus`, `users.disabled_at`) is not found until a newer
access token enables them. A browser sends a certificate along by itself, and CORS doesn't keep other sites from opening a
WebSocket, so only `/ws` accepts one on a WebSocket handshake (`guardWebSocket`): its handler then requires the server's own
origin or one listed by name in `CORS_ALLOWED_ORIGINS`, where `*` doesn't count.

Screens, Universam's browsers without a user, send a token its API signed (tmd-kit `screentoken`), picked by its `iss`
claim. `auth.ScreenMiddleware` takes it from the `Authorization` header only, and `infrastructure/screens` verifies it and
resolves the user it names to their enabled account. The request acts as that account, limited to the maps of the token
(`access.Principal.ScreenGrant`) and to the routes a map is drawn from (`screenRoute`). `/ws` and `/mcp` don't take one.

MCP tokens (`tmd_tiles_mcp_…`) are tmd-kit `mcptoken`s. Only `MCPTokenMiddleware` accepts them, and only from the
`Authorization` header, so a leaked MCP token reaches only the MCP tools its scopes allow.

Tokens are managed on tmd-kit's routes (`tokenhttp`): `/api/tokens`, `/api/mcp-tokens` and, for members of
`ADMIN_GROUP` (the access token's groups claim, not the `is_admin` flag), `/api/service-accounts/{name}/tokens`. They
require a full-access sign-in with the provider (`auth.Principal.IsOIDC`), so no token, API key or read-only access
token can mint more. The first use of a service account's routes creates its account, without permissions
(`postgres.Store.EnsureServiceAccount`). `recordTokenChanges` records each token created or revoked there in the audit log,
which also tells the owner's open UIs. A token's owner loses their tokens when the API's directory sync disables them
(`userbus`) and when their account is deleted here (`DeleteUser`): tmd-kit's tables have no foreign key to `users`, so
the next sign-in would otherwise bring them back.

### Cryptography

| Where | What |
| --- | --- |
| API-key JWTs | RS256 with caller-held keys of at least 2048 bits. `POST /keys/generate` creates 2048-bit pairs |
| Sync requests | RS256 with this server's 4096-bit `server.key`, `aud` set to the remote's UUID |
| OIDC | Access and back-channel logout tokens verified against the issuer's JWKS. The UI signs in with PKCE S256 (oidc-client-ts) |
| MCP and API tokens | tmd-kit's: 256 random bits from `crypto/rand`, base62. Only their SHA-256 digest is stored |
| Transport | TLS is terminated by the reverse proxy. The database connection uses TLS when the DSN asks for it |

## Authorization

[`internal/usecase/access`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/usecase/access) owns the permission model. `Policy` answers questions like "may this caller
see, change or administer this map or version" as `(bool, error)` and knows nothing about HTTP. The effective
permissions combine:

- the user's global flags and the flags of their groups (an admin holds every flag, see `domain.Permissions.Effective`)
- map ownership
- per-user and per-group map grants
- version visibility (older versions can be hidden from viewers)
- the narrower scope of an API key (maps and versions) or an MCP token (maps)

Admin-only routes (the `admin` group) also refuse API keys, API tokens and read-only access tokens
(`auth.IsDelegatedCredential`), whoever they belong to: they serve automation and sync, which never need those routes,
so a leaked one can't manage users, keys or sync remotes. For the same reason none of them may manage tokens
(tmd-kit's token routes require a full-access sign-in), so a leaked one can't mint more. Inside the regular routes an
API token gets everything its owner gets, an admin's "sees every map" included.

The `require*` helpers in `handler` (`authz.go`, `maps.go`) only turn `Policy`'s answers into 403, 404 or 500
responses. The REST handlers, the WebSocket event filter and the map copy all go through the same `Policy`, so they
apply the same rules. `accesstest.Store` is an in-memory fake that lets the rules be tested without Postgres.

## Persistence

[`internal/infrastructure/postgres`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/infrastructure/postgres) is the only package that talks to Postgres. It uses pgx (`pgxpool`) with
hand-written SQL.

- **Schema.** `Migrate` runs on every startup and applies the pending goose migrations embedded from
  `internal/infrastructure/postgres/migrations/`, under a Postgres advisory lock so instances starting together apply them once.
  `00001_baseline.sql` is the schema the last GORM release (v7.0.0) left behind, written with `IF NOT EXISTS` and
  guarded constraint additions so it adopts such a database as well as creating a new one; it refuses databases
  older than v7.0.0. Schema changes are new numbered files; a released migration is never edited.
- **Caching.** Hot-path reads go through a generic `ttlCache`: maps, current versions, aliases, permissions, map
  grants, and API keys and their scopes. Tile serving relies on it most. Every mutation
  must invalidate the entries it affects, using a single key, `invalidateWhere` or `clear`.
- **Version numbers.** `IncrementMapVersion` assigns the next integer version. A version counts as complete only
  once its `map_versions` row exists.

## Tile storage

[`internal/infrastructure/tilearchive`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/infrastructure/tilearchive) owns the on-disk layout:

```
<data-root>/
  <map uuid>/<version>/z/x/y.png   extracted tiles
  <map uuid>/<version>/index.json  list of every tile in the version
  archives/<map uuid>_<version>.zip  pre-built download archive
  archives/<map uuid>_<version>.sha256  at a read-only cache: the version is complete
  uploads/<upload id>.part         the data of a resumable upload so far
  uploads/<sha256>.part            at a read-only cache: the archive downloaded so far
```

An upload (`POST /maps/{id}/upload`, [`upload.go`](https://github.com/Nils-witt/TMD-Tiles/blob/main/internal/delivery/http/handler/upload.go)) follows these steps:

1. Buffers the upload (up to `MAX_UPLOAD_BYTES`) to a temp file.
2. Extracts it into a staging directory, with zip-slip protection.
3. Writes `index.json`, computes the bounds and builds the zip archive.
4. Records the version with `IncrementMapVersion`.
5. Renames the staging directory into place and moves the archive into `archives/`.

If the archive fails to move, the upload still succeeds. The archive handlers fall back to zipping on the fly, and
the next startup backfill rebuilds the archive.

A resumable upload ([`upload_sessions.go`](https://github.com/Nils-witt/TMD-Tiles/blob/main/internal/delivery/http/handler/upload_sessions.go)) gets the archive in
chunks instead, for large archives over unreliable links (the tile generator's `upload` command):

1. `POST /maps/{id}/uploads` announces the archive's size and SHA-256. It creates an `upload_sessions` row (at most 3
   unexpired ones per user), which expires 24 hours after its creation, and an empty part file
   ([`uploadparts`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/infrastructure/uploadparts)).
2. Each `PATCH /maps/{id}/uploads/{uploadId}` sends up to 32 MiB starting at its `Upload-Offset`. The handler leases
   the row (`locked_until`, so only one request writes), truncates the part file to the offset, writes and fsyncs
   the chunk and only then records the new offset. A chunk is stored whole or not at all, so a client that loses an
   answer asks `HEAD` for the offset and goes on from there.
3. `POST .../complete` marks the row `finalizing`, checks the SHA-256 and runs the same steps as a single upload
   (`publishVersion`) on the part file. Only then does the version go live. Afterwards, or when the archive turns out
   unusable, the row and the part file are deleted; after a server error the row is released for a retry.

The sweeper deletes the rows past their expiry and their part files at startup and every 15 minutes, so an
unfinished upload's data is gone at most 24 hours and 15 minutes after it started. A completion still running keeps
its row until its lease ends. The sweeper also removes part files without a row (left by a crash) and staging
directories (`<map uuid>/.upload-*`) older than 24 hours, which a server stopped mid-upload left behind.

[`internal/usecase/mapdata`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/usecase/mapdata) deletes maps and versions for both the REST handlers and the
sync worker. It deletes the rows first, so the map or version is gone as soon as that succeeds, then the files
(through its `Files` port, which `tilearchive.DataRoot` implements). Files that can't be removed come back as
`ErrFilesLeft`, which callers log instead of failing on. Authorization, auditing and events are left to the caller.

## Change propagation: audit log and realtime events

After a mutation succeeds, a handler calls `auditlog.Record` with a `Change` built by that entity's constructor
(`auditlog.Map`, `MapVersion`, `GeoObject`, ...). That one value produces both:

- the audit log row (best-effort: a failure is logged, never returned to the client), and
- an `events.Event` published to the `events.Hub`.

A mutation that skips `Record` sends no realtime notification.

A few account changes come from no handler's mutation, so the store records them itself (`recordAccountChange`,
the same audit row and events as `Record`), and logs them:

- provisioning an account on the first use of its OIDC access token (`provision`)
- group membership changing to follow the IdP's groups claim (`sync_groups`), and admin status with it
  (`grant_admin`, `revoke_admin`), all with the actor `oidc-sync`

Rejected API-key or OIDC access tokens are only logged; signing in and out happens at the provider. Audit log entries
older than `AUDIT_LOG_RETENTION` (365 days by default) are deleted daily.

`events` (in `usecase`) depends on `domain` only, so the store, the handlers and the sync workers can all publish to it
without an import cycle. Events
carry only identifiers, never entity data, so clients refetch through the permission-checked REST API. Publishing
never blocks. A subscriber that falls behind gets a `resync` message instead.

`GET /ws` ([`ws.go`](https://github.com/Nils-witt/TMD-Tiles/blob/main/internal/delivery/http/handler/ws.go)) authenticates once, when the connection is upgraded. It filters
each event per subscriber with `mayReceive`, which checks admin status, map visibility and whether the user or
their group is the target of a permission change. That last check also lets a user hear of changes to their own
account and to the groups they belong to (`auditlog.User`, `auditlog.Group`), so their UI picks up new global
permissions at once; a deleted group's event carries its former members, since membership is gone by then. API key,
API key scope, sync remote and audit log events reach admins only. The connection is send-only. In the frontend,
`RealtimeConnection.ts` and `realtimeInvalidation.ts` turn these events into TanStack Query invalidations.

## Sync between instances

[`internal/infrastructure/sync`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/infrastructure/sync) mirrors maps from other tile servers.

- `Manager` reconciles `sync_remotes` rows into one worker goroutine per remote. It starts, stops and restarts
  workers when their config changes. `Reconcile` and `Trigger` let the admin API act on a remote immediately.
- Each worker polls on an interval. A listener on the remote's `/ws` also triggers an extra run when something
  changes. That listener only speeds things up: the poll loop is what eventually makes the mirror consistent.
- A remote's base URL must be `https://` (`domain.ValidateBaseURL`), unless `SYNC_ALLOW_HTTP` allows plain
  `http://`. Remotes saved before this check keep running, and the manager logs a warning when it starts one.
- `Client` authenticates as an API key on the remote. Every request carries a new short-lived RS256 JWT, signed
  with this server's key pair, with this server's UUID as `kid` and the remote's UUID (read once from its `/version`)
  as `aud`. The public key has to be registered on the remote as an API key under this server's UUID.
- One run pulls the selected maps, their missing versions, aliases, GeoJSON layers and geo objects. It also deletes
  mirrored maps that disappeared on the remote. The diffing logic (`versionsToPull`, `reconcileAliases`,
  `reconcileGeoObjects`, ...) is pure and unit-tested apart from the database.
- `pullVersion` extracts into a staging directory and rebuilds the index and bounds locally instead of trusting the
  remote's. It records the version last, so a crash only causes the work to be redone.
- Mirrored maps are read-only locally, except for their permissions and owner. Handlers refuse other writes with
  `requireNotSynced` (409).

## Address server

[`internal/infrastructure/addresssync`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/infrastructure/addresssync) connects to one address-serv instance,
configured with `ADDRESS_URL` and a static API token (`ADDRESS_TOKEN`, `tmd_address_api_…`), or found by service discovery. Without it,
`/address-search` and `/address-reverse` answer 503 and `/version` reports `addressServerAvailable: false`, which hides
the related UI.

- `GET /address-search` proxies the address server's address search for the geo object forms, so the token never
  reaches the browser.
- `GET /address-reverse` proxies the address server's reverse lookup (`/api/reverse`), returning the house numbers
  nearest to a position for the geo object form's "Look up address" button.
- Maps with `address_sync_enabled` have the geo objects of their current version pushed by `Syncer`. Each pushed
  object's address-serv `externalId` is `tileserve:<server uuid>:<map uuid>:<object uuid>`, so the syncer can list a
  map's objects by prefix, and several tile server instances can share one address server.
- A run (`ReconcileMap`) matches each object to an address-serv street by name, plus city and district when set. It
  matches the house number too when one exists, then upserts what changed and deletes what is gone. Objects without
  an unambiguous street are skipped. The outcome lands in `address_sync_states` (shown by `GET /maps/{id}`) and is
  announced as a map event with action `address_sync`.
- Runs are driven by hub events for geo objects and maps, debounced so bulk edits cause one run. `ReconcileAll`
  runs at startup, after a hub resync and every `ADDRESS_SYNC_INTERVAL`. It also removes the objects of maps that
  were deleted or switched off, since an event for them may have been missed.
- Only the syncer's own goroutine talks to the address server, so runs never overlap.

## MCP server

[`internal/delivery/http/mcpserver`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/delivery/http/mcpserver) serves `/mcp`. Each tool is a thin adapter: it turns the call into an
in-process request against the existing REST handler, using the already-authenticated context. All map, version and
grant authorization therefore stays in `handler` and `access`. What `mcpserver` adds is a check of the token's own
scopes before a tool runs (`domain.MCPGrantsOf`): read, write or delete access per area (`maps:read`,
`layers:write`, `geo-objects:delete`, …), and whether the token may create maps (`maps:create`). A token holds none
of these unless its owner granted them, and `kittokens.Authorizer` drops `maps:create` while its owner may not create
maps; the REST handlers check everything else against the owner's current rights. Which maps a token reaches comes
from its `map:<uuid>` scopes or `maps:*` (`access.Principal.MCPGrants`). A map a token limited to a list creates or
copies is added to its scopes by tmd-kit's `mcptoken.Service.AddScope`, which holds it to the owner's rights and to
`kittokens.MaxMapScopes`: a token at that cap creates the map but can't reach it (logged as a warning).

## Frontend

`frontend/` is a Vite + React + MUI app with React Router, on the same tooling and libraries as the TMD SPA.
`frontend/embed.go` embeds its `dist/` folder, and
[`internal/delivery/http/spa`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/delivery/http/spa) serves it. Real files are served directly, and any other path
falls back to `index.html` so the client-side router can handle `/ui/...` deep links (it sends any other path to
`/ui/`). API access goes through `api/ApiClient.ts` and the TanStack Query hooks in `hooks/`. The UI is in English
only, with its strings written inline. Its icons come from a Material Symbols font cut down at build time to the icons
the UI lists (`scripts/subset-icon-font.mjs`), a few kB instead of the 4 MB font.

The UI signs in at the OIDC provider with oidc-client-ts (`api/oidc.ts`, `contexts/AuthProvider.tsx`): the
authorization code flow with PKCE, as the public client `OIDC_CLIENT_ID`, with the provider, client and scopes from
`GET /ui-config`. The provider sends the browser back to `/ui/callback`, and after sign-out to `/ui/login`. The
tokens live in `sessionStorage`, so a session ends with the tab. The access token is renewed with the refresh token
(`offline_access`) shortly before it expires and after a 401, never in a hidden iframe. `ApiClient` sends it in the
`Authorization` header, MapLibre's tile requests too, and `RealtimeConnection` as `?token=`, reconnecting whenever it
changes. Without a session of the provider, the UI asks `GET /permissions/me` without a token: if the server answers, a client
certificate signs the user in (`probeCertificate`, `auth/session.ts`), and requests and `/ws` go without a token. Managing
tokens then asks for a sign-in with the provider. Which account the server resolved the token to comes from `GET /permissions/me`, and what it may do with each map
from the `access` the map routes send (`access.Policy.MapAccess`): the UI disables every action that would be refused,
on top of what a synced map refuses anyway (`features/maps/mapAccess.ts`). The page and folder conventions are in
[`frontend/README.md`](https://github.com/Nils-witt/TMD-Tiles/blob/main/frontend/README.md).

## Package map

The packages follow the clean-architecture layout every TMD service uses (api's is the model):

- `internal/domain`: the entities, their validation rules, the sentinel errors, and the vocabularies of the change
  events and the MCP scopes. It imports no other package of the module. The entities carry `db` tags, since the
  repository scans rows straight into them.
- `internal/usecase`: the business rules and the ports they need, depending on `domain` only. The use cases live in
  sub-packages; the package itself holds what the adapters and the delivery exchange beyond the entities
  (`AccessToken`).
- `internal/infrastructure`: the adapters to the outside (Postgres, the tile files, tmd-kit's tokens, the identity
  provider, the address server, the other tile servers). They implement the use cases' ports, and import `domain`
  and `usecase`, not the delivery.
- `internal/delivery/http`: the router, the middleware, the handlers and the MCP server.
- `cmd/tiles` wires them together; `internal/config` reads the environment.

The handlers still run most of their logic against `postgres.Store` and `tilearchive` directly, and the router's
`Deps` names the adapters' types, so `delivery` imports `infrastructure`. Moving that logic behind use cases is a
rewrite of the handlers rather than a move, and is left for later.

| Package | Responsibility |
| --- | --- |
| `cmd/tiles` | Startup and shutdown, the `healthcheck` subcommand, the wiring of tmd-kit's logout, logoutbus, userbus and servicebus |
| `internal/config` | The environment variables: the `Config` struct, its defaults and validation |
| `internal/domain` | Entities, inputs and filters, permission flags, sentinel errors, name and color rules, change events, MCP scopes (`MCPGrants`), `ValidateBaseURL` |
| `internal/usecase` | `AccessToken`, the identity an access token authenticates |
| `internal/usecase/access` | Permission rules (`Policy`, `Principal`) and the test fake `accesstest` |
| `internal/usecase/events` | Non-blocking fan-out of change events to subscribers (`Hub`) |
| `internal/usecase/mapdata` | Deleting maps and versions across rows and files |
| `internal/infrastructure/postgres` | Postgres persistence, schema migration (`migrations/`), read caches |
| `internal/infrastructure/tilearchive` | Disk layout, extraction, tile index, bounds, archives, copies |
| `internal/infrastructure/tilereplica` | Hashing the archives for the [read-only caches](../operations/caches.md), and getting them there |
| `internal/infrastructure/uploadparts` | The part files of resumable uploads under `<data-root>/uploads/` |
| `internal/infrastructure/kittokens` | tmd-kit's API and MCP tokens for this server: the scope catalogue, the `Authorizer`, owner to account |
| `internal/infrastructure/oidc` | OIDC access tokens, account provisioning, group sync |
| `internal/infrastructure/sync` | Mirroring from remote instances |
| `internal/infrastructure/addresssync` | Address search and pushing geo objects to an address server |
| `internal/delivery/http` | The route table: every route, its auth guard, and the CORS wrapper |
| `internal/delivery/http/auth` | Bearer-token middleware (access tokens, API tokens, API-key JWTs), the read-only rule, MCP-token middleware, `PrincipalFromContext` |
| `internal/delivery/http/auth/jwt` | Verifying API-key JWTs, reading the bearer token |
| `internal/delivery/http/handler` | REST handlers (one file per resource), `/ws` and the back-channel logout endpoint |
| `internal/delivery/http/handler/auditlog` | `Record`: the audit entry plus the change event for each mutation |
| `internal/delivery/http/mcpserver` | MCP tools on top of the REST handlers |
| `internal/delivery/http/httputil` | JSON I/O, path parameters, CORS, security headers, client-IP resolution |
| `internal/delivery/http/requestlog` | The request log middleware |
| `internal/delivery/http/spa` | Serving the embedded SPA |
| `internal/delivery/http/docs` | The OpenAPI spec, served at `/openapi.yaml` |

The packages every TMD service shares come from [tmd-kit](https://github.com/Nils-witt/TMD-Kit):

| tmd-kit package | Used for |
| --- | --- |
| `buildinfo` | Build metadata set through `-ldflags` |
| `logging` | The slog handler (`LOG_FORMAT`, `LOG_LEVEL`) |
| `health` | `/health`, `/ready`, `/api/status` and the `healthcheck` subcommand |
| `oidcauth` | Verifying the provider's access tokens and back-channel logout tokens |
| `logout` | Applying back-channel logouts: refuses the access tokens issued before them and closes `/ws` (`sessionEnder` in `cmd/tiles/logout.go`), the outbox |
| `logoutbus` | Sharing back-channel logouts with the other services over RabbitMQ |
| `servicebus` | Service discovery over RabbitMQ: announces this server and gets address-serv's URL and an API token (`cmd/tiles/discovery.go`) |
| `tokens`, `tokens/apitoken`, `tokens/mcptoken`, `tokens/tokenhttp` | Static API and MCP tokens: their tables, checking them, and the token routes |
| `auth` | The `Principal` the token routes check (stored by `auth.Middleware`; tmd-kit's own middleware isn't used) |
| `userbus` | Revoking the tokens of users the API's directory sync disables (`cmd/tiles/tokens.go`) |
| `serverkey`, `serverid` | This server's persistent key pair and UUID |

## Back-channel logout across services

A user who signs out at the provider is signed out everywhere. The provider sends a logout token to
`/login/oidc/backchannel-logout`, and tmd-kit's `logout.Service` verifies it (`oidcauth`) and then:

1. stores it in `provider_logouts`, so it survives a restart and the other replicas load it within 5 seconds,
2. refuses the provider access tokens issued before it (`oidc.AccessTokenAuthenticator`),
3. closes the `/ws` connections of the user it names by `sub` (`events.Hub.DisconnectUser`, close code 1008). A
   logout naming only a `sid` can't be traced to a user, so those connections stay open until they reconnect, when
   the refused token fails, and
4. with `AMQP_URL`, publishes it to the RabbitMQ fanout exchange `oidc.logout`.

The web UI's refresh token is the provider's, so the provider ends it itself; the UI's next renewal fails and it
signs out.

The API and address-serv do the same with the logouts they receive, and this server applies theirs from its own
durable queue `oidc.logout.tiles`, which its replicas share. `provider_logouts` is also the outbox: a logout
received while RabbitMQ is down is published once it is back. The broker keeps the logouts published while this
server is down. A message is JSON with `schema_version` 1: `id` (SHA-256 of the issuer and the token's `jti`),
`issuer`, `subject` and/or `sid`, `issued_at` (the token's `iat`) and `origin`. Subjects are matched across issuers,
like OIDC accounts are.
