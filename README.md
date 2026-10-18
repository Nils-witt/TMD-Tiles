# tileserve-go

A small Go HTTP server for managing maps and their versioned tile uploads behind JWT authentication.
Users are stored in a Postgres `users` table (bcrypt-hashed passwords). Uploaded map versions are extracted to
`<data-root>/<uuid>/<version>/` on disk and served back at `/maps/<uuid>/version/<version>/...`.

The full API is documented in [`openapi.yaml`](cmd/tileserve-go/openapi.yaml) (OpenAPI 3.0), and served at
runtime from `/openapi.yaml` — view it with any Swagger/OpenAPI tool (e.g. paste into
https://editor.swagger.io, or `npx @redocly/cli preview-docs openapi.yaml`).

A browser UI (a Vite + React app, see [`frontend/`](frontend)) is served at `/ui/` — sign in there directly, it
drives the same JSON API described below. It covers maps (create/edit/delete, upload versions, view history,
preview on an interactive [MapLibre GL](https://maplibre.org/) map), users, groups, sync remotes, and the audit
log for admins. `/login` serves the same app's login page, which also works as a standalone way to obtain a raw
JWT for API use.

## Building from source

The UI is built separately and embedded into the Go binary via `go:embed`, so building from source requires
Node in addition to Go:

```sh
npm --prefix frontend ci
npm --prefix frontend run build
go build ./cmd/tileserve-go
```

(`go run`/`go build`/`go vet` will fail with a missing-file embed error until `frontend/dist` has been built at
least once.)

## Run

```sh
go run ./cmd/tileserve-go \
  -jwt-secret changeme \
  -db-dsn "postgres://user:pass@localhost:5432/tileserve?sslmode=disable" \
  -seed-username admin \
  -seed-password changeme \
  -data-root ./data
```

The `users` table is created automatically on startup if it doesn't exist. `-seed-username`/`-seed-password`
create that account if it isn't already present (no-op otherwise) — useful for bootstrapping the first user.

### Status check

```sh
go run ./cmd/tileserve-go status -port 8085
```

Hits `/healthz` on the given (or default) port and reports whether a local server is up, exiting `0` if so and `1`
otherwise. It doesn't touch the database or any other server dependency.

## Usage

```sh
# get a token (default TTL of 24h)
curl -X POST localhost:8085/login -d '{"username":"admin","password":"changeme"}'

# request a token with a custom TTL (in seconds, capped at 7 days)
curl -X POST localhost:8085/login -d '{"username":"admin","password":"changeme","ttl_seconds":3600}'
```

The token can be used on any endpoint below either as `Authorization: Bearer <token>` or as a `?token=<token>`
query parameter.

### Maps API

Authenticated CRUD for a `maps` table (`uuid`, `name`, `description`, `currentVersion`, `visibleToAll`, `anonymousAllowed`,
`createdAt`, `updatedAt`, `createdBy`, `updatedBy`). `createdBy`/`updatedBy` are set from the JWT subject.

```sh
# create (private by default; add "visibleToAll":true to make it visible to every authenticated user)
curl -X POST localhost:8085/maps -H "Authorization: Bearer <token>" -d '{"name":"world","description":"World basemap","currentVersion":"1"}'

# list (only maps the acting user can see — see "Map visibility" below)
curl localhost:8085/maps -H "Authorization: Bearer <token>"

# get one
curl localhost:8085/maps/<uuid> -H "Authorization: Bearer <token>"

# update (replaces name/description/currentVersion/visibleToAll)
curl -X PUT localhost:8085/maps/<uuid> -H "Authorization: Bearer <token>" -d '{"name":"world","description":"World basemap","currentVersion":"2"}'

# delete
curl -X DELETE localhost:8085/maps/<uuid> -H "Authorization: Bearer <token>"

# upload a new version: the request body is a zip file, extracted to
# <data-root>/<uuid>/<version>/, where <version> is one more than the highest
# version recorded in the map_versions history (0 if none yet). The response
# is the updated map, with the new current version.
curl -X POST localhost:8085/maps/<uuid>/upload -H "Authorization: Bearer <token>" --data-binary @version.zip

# copy a map: versions, geo objects, layers, aliases (and permissions, see "Copying a map"); the name is optional
curl -X POST localhost:8085/maps/<uuid>/copy -H "Authorization: Bearer <token>" -d '{"name":"world (draft)"}'

# list upload history for a map (most recent first)
curl localhost:8085/maps/<uuid>/versions -H "Authorization: Bearer <token>"

# fetch an extracted tile file from a given version
curl localhost:8085/maps/<uuid>/version/<version>/0/0/0.png -H "Authorization: Bearer <token>"

# compute the real-world bounds of a version's tile pyramid (used by the UI to center/zoom the preview map)
curl localhost:8085/maps/<uuid>/version/<version>/bounds -H "Authorization: Bearer <token>"
```

`GET /maps/<uuid>/version/<version>/...` serves files straight out of `<data-root>/<uuid>/<version>/` (no `can_*`
action permission required — same as the other read endpoints). It's also the one endpoint that can be called with
**no bearer token at all** if the map has `anonymousAllowed: true` — see "Anonymous tile access" below; otherwise
the acting user must still be able to *see* the map, same as everything else (see "Map visibility"). `.../bounds` is
computed on the fly by scanning that directory's `z/x/y.png` layout (no bounds are stored): it returns the lon/lat
bounding box of the tiles at the lowest zoom level present, along with that level as `minZoom` and the highest level
present as `maxZoom`; unlike raw tile files, `.../bounds` always requires authentication and view access.

Each `/upload` writes a row (`version`, `createdAt`, `createdBy`) to a separate `map_versions` table in the same
transaction that bumps the map's `currentVersion`, giving a full history of every version ever uploaded. That
history — not the map's `currentVersion` field — is the source of truth for picking the next version number, so
manually changing `currentVersion` via `PUT` can't cause a later upload to collide with or overwrite an existing
version directory. Deleting a map cascades and removes its version history too. Uploads are capped at 1 GiB and
require the `can_create` permission (see below).

The zip's contents should form a numeric tile pyramid: every directory name must be all digits, and every file
must be named `<number>.png` (e.g. `3/1/2.png`, or `5.png` at the top level). Entries that don't match this —
non-numeric directories, non-`.png` files, non-numeric filenames, symlinks, path-traversal attempts — are silently
skipped (and logged server-side) rather than failing the whole upload; everything else in the zip still gets
extracted and the version is still created (even if it ends up empty).

After extraction, the server writes an `index.json` alongside the tiles listing every `{z, x, y}` tile found (sorted
by z, then x, then y), e.g. `{"tiles":[{"z":1,"x":0,"y":0},{"z":3,"x":1,"y":2}]}`. It's served like any other file at
`GET /maps/{id}/version/{version}/index.json`, letting a client enumerate a version's tiles without probing
coordinates blindly. On startup, the server also walks `-data-root` and backfills a missing `index.json` for any
existing map/version directory that doesn't already have one (e.g. one extracted by an older build), so this never
requires a re-upload.

Every user has global permission flags — `can_create`, `can_edit`, `can_delete`, `can_edit_geo_objects`,
`can_delete_geo_objects`, `can_view_all`, `can_view_all_versions`, and `is_admin` — checked on the corresponding
requests (`is_admin` also gates the Users API below). Seeded/new users default to `true` for every flag except
`can_view_all` and `can_view_all_versions`, which default to `false` and must be granted explicitly (see below).

#### Map visibility

Maps are **private by default** (`visibleToAll: false`). A map is visible to a user if any of the following is
true: it's marked `visibleToAll`, the user created it, the user is an admin, the user's global `can_edit`,
`can_delete`, `can_edit_geo_objects`, or `can_delete_geo_objects` permission already lets them act on every map (so
hiding one from view would be inconsistent), the user holds `can_view_all` (a standalone permission granting view
access to every map without also granting any ability to modify one) or `can_view_all_versions` (see below), or the
user holds a per-map `can_view`/`can_edit`/`can_delete`/`can_view_all_versions` grant (see below). `GET /maps` only returns maps the acting user can see; `GET
/maps/<uuid>`, `.../versions`, `.../version/<version>/...`, and `.../version/<version>/bounds` all return `403
Forbidden` for a map the acting user can't see.

#### Version visibility

Seeing a map does not mean seeing all of its versions: **view access only covers the map's current version.** Every
version-scoped request (`.../version/<version>/...` — tiles, bounds, archive, geo objects, layers — whether addressed by
number, alias or `current`) for any other version returns `403 Forbidden`, and `GET /maps/<uuid>/versions` lists only
the current version. A version is open to everyone who can see the map while it is current, and stays open to the
users below after a newer one takes its place. Seeing every version requires one of:

- the user is an admin or owns the map,
- the user holds a global `can_edit`, `can_delete`, `can_edit_geo_objects`, `can_delete_geo_objects` or
  `can_view_all_versions` permission (through their own flags or a group's),
- the user holds a per-map (or per-group) `can_edit`, `can_delete`, `can_edit_geo_objects`, `can_delete_geo_objects` or
  `can_view_all_versions` grant.

`can_view_all` and `can_view` (global or per map), `visibleToAll` and anonymous access grant the current version only.
`can_view_all_versions` also implies view access to the map itself, like the edit and delete permissions do. An API
key acts with its user's permissions, so **a sync remote's API key must belong to a user who may view all versions**
(an admin, say) — otherwise the remote lists only its current version and the mirror silently misses the older ones.

Upgrading: existing users and grants get `can_view_all_versions = false`, so anyone who only had view access loses the
older versions until it is granted. That includes anonymous clients pinned to a version (or an alias for one) that is
no longer current.

#### Anonymous tile access

Independent of visibility, a map can opt in to letting `GET /maps/<uuid>/version/<version>/...` (raw tile files
only — nothing else) be fetched with **no bearer token whatsoever**, via `anonymousAllowed: true`. This is for
embedding a map's tiles directly in a public page/app without requiring viewers to hold a token. It's off by
default and unrelated to `visibleToAll`: a map can be private (`visibleToAll: false`, invisible in `GET /maps` and
its own `GET` to anyone without permission) while still serving tiles anonymously, or public in the UI while still
requiring a token for its tiles.

```sh
# make a map's tiles fetchable anonymously
curl -X PUT localhost:8085/maps/<uuid> -H "Authorization: Bearer <token>" \
  -d '{"name":"world","currentVersion":"2","anonymousAllowed":true}'

# now works with no Authorization header at all
curl localhost:8085/maps/<uuid>/version/<version>/0/0/0.png
```

Two server-wide settings further restrict this, on top of each map's own `anonymousAllowed` flag:
`-anonymous-disabled`/`ANONYMOUS_DISABLED` turns anonymous tile access off entirely regardless of what any map has
configured, and `-anonymous-allowed-subnets`/`ANONYMOUS_ALLOWED_SUBNETS` (a comma-separated CIDR list, e.g.
`10.0.0.0/8,192.168.1.0/24`) limits it to clients whose IP falls within one of those subnets — empty (the default)
means unrestricted. The client IP is the connection's remote address unless that address is listed in
`-trusted-proxies`/`TRUSTED_PROXIES` (comma-separated CIDR subnets or single IPs of your reverse proxies, e.g.
`10.0.0.1,172.16.0.0/12`). Only for requests from a trusted proxy is `X-Forwarded-For` read, right to left, skipping
entries that are themselves trusted proxies; the first remaining entry is the client, and anything left of it (which
the client could have sent itself) is ignored. `X-Real-IP` is used when a trusted proxy sends no `X-Forwarded-For`.
Leave `-trusted-proxies` empty when nothing sits in front of tileserve-go; behind a proxy, set it, or every request
appears to come from the proxy's address.

#### Copying a map

`POST /maps/<uuid>/copy` creates a copy of a map that the acting user owns. It needs global `can_create` (like creating
a map) and view access to the original. The copy gets the original's `visibleToAll`/`anonymousAllowed` flags and a
new UUID, plus everything attached to the versions the user may see: their tiles (copied on disk, so the copy is
independent of the original), geo objects (with new UUIDs), layers and the aliases pointing at them. Versions keep
their numbers, timestamps and authors, so uploads to the copy carry on numbering from there. **Which versions are copied
follows version visibility**: someone who may view all versions gets all of them, everyone else only the current
one. The original's per-user and per-group permission grants are copied only if the acting user could list them
(an admin or the original's owner); for anyone else they're left out rather than revealed. A synced map can be copied —
the copy is a plain local map that can be edited. The optional body's `name` defaults to the original's name plus
` (copy)`.

#### Synced maps

A map mirrored from a sync remote carries `syncRemoteId` (and `syncRemoteName`, for display) in its JSON; both are
absent on a map that only lives on this server. The next sync would overwrite any local change, so such a map is
**read-only**: updating it, uploading versions, changing its aliases, geo objects, layers or versions, and deleting it
all return `409 Conflict`. Its permissions (per-user and per-group grants) and its owner stay manageable. A synced map
is only ever deleted by the sync itself: once the remote no longer lists it (deleted there, or no longer visible to the
sync API key), the next sync pass deletes the local copy along with its versions and files. A map that is merely
deselected from the remote's map selection is still listed upstream and stays.

#### Per-map permissions

On top of the global flags, admins can grant a specific user `can_view`/`can_edit`/`can_delete`/`can_view_all_versions` on a single map,
without giving them the matching global permission (which would apply to every map). A per-map grant only ever
adds capability — a user who already has the global flag doesn't need one, and a grant can't take capability away
from someone who does. `PUT`/`DELETE /maps/<uuid>` and `POST /maps/<uuid>/upload` all accept either the global flag
or a matching per-map grant; an edit, delete or view-all-versions grant also implies view access.

```sh
# list a map's per-user grants
curl localhost:8085/maps/<uuid>/permissions -H "Authorization: Bearer <token>"

# grant (or replace) alice's view+edit access to just this map
curl -X PUT localhost:8085/maps/<uuid>/permissions/alice -H "Authorization: Bearer <token>" \
  -d '{"canView":true,"canEdit":true,"canDelete":false}'

# let bob see every version of this map, not just the current one
curl -X PUT localhost:8085/maps/<uuid>/permissions/bob -H "Authorization: Bearer <token>" \
  -d '{"canView":true,"canViewAllVersions":true}'

# revoke it
curl -X DELETE localhost:8085/maps/<uuid>/permissions/alice -H "Authorization: Bearer <token>"
```

Managing per-map permissions requires `is_admin`, same as the Users API.

#### Version aliases

Anywhere a `{version}` path segment is accepted (raw tile files, `.../bounds`, `.../geo-objects`), it may be a real
numeric version, the literal keyword `current` (resolves to the map's `currentVersion`), or a user-defined alias
pointing at a specific uploaded version.

```sh
# list a map's aliases
curl localhost:8085/maps/<uuid>/aliases -H "Authorization: Bearer <token>"

# point "stable" at version 3 (creates it, or repoints it if it already exists)
curl -X PUT localhost:8085/maps/<uuid>/aliases/stable -H "Authorization: Bearer <token>" \
  -d '{"version":"3"}'

# fetch tiles via the alias instead of the literal version number
curl localhost:8085/maps/<uuid>/version/stable/0/0/0.png -H "Authorization: Bearer <token>"

# delete it
curl -X DELETE localhost:8085/maps/<uuid>/aliases/stable -H "Authorization: Bearer <token>"
```

An alias name may not be `current` (reserved) or purely numeric (would be ambiguous with a real version), and its
target `version` must already exist in the map's upload history. Managing aliases requires the acting user's global
`can_edit` permission or a matching per-map `can_edit` grant — the same rule as editing a map's `currentVersion` via
`PUT /maps/<uuid>` — unlike per-map permissions above, it is **not** admin-only.

#### GeoObjects API

Authenticated CRUD for a `geo_objects` table (`uuid`, `name`, `externalId`, `latitude`, `longitude`, `street`,
`housenumber`, `postcode`, `city`, `cityDistrict`, `createdAt`, `updatedAt`, `createdBy`, `updatedBy`). Every geo object is tied to one
specific map version (`mapUuid` + `version`, immutable after creation) — e.g. addresses or points of interest
belonging to a particular tile-pyramid upload. Requires view access to the map to read, `can_edit` (global or
per-map) to create/update, and `can_delete` (global or per-map) to delete.

```sh
# create a geo object for a given map version
curl -X POST localhost:8085/maps/<uuid>/version/<version>/geo-objects -H "Authorization: Bearer <token>" \
  -d '{"name":"Town Hall","externalId":"ext-1","latitude":52.5,"longitude":13.4,"street":"Main St","housenumber":"1","postcode":"12345","city":"Berlin","cityDistrict":"Mitte"}'

# list a version's geo objects
curl localhost:8085/maps/<uuid>/version/<version>/geo-objects -H "Authorization: Bearer <token>"

# get one
curl localhost:8085/maps/<uuid>/version/<version>/geo-objects/<geoObjectUuid> -H "Authorization: Bearer <token>"

# update (replaces name/externalId/latitude/longitude/street/housenumber/postcode/city/cityDistrict)
curl -X PUT localhost:8085/maps/<uuid>/version/<version>/geo-objects/<geoObjectUuid> -H "Authorization: Bearer <token>" \
  -d '{"name":"Town Hall","latitude":52.5,"longitude":13.4}'

# delete
curl -X DELETE localhost:8085/maps/<uuid>/version/<version>/geo-objects/<geoObjectUuid> -H "Authorization: Bearer <token>"
```

#### GeoJSON layers API

A map version can carry any number of named GeoJSON layers, which the web UI (the "Layers" tab of the map preview) draws
over the version's tiles. They live in the database (`map_version_layers`), tied to one version like geo objects, and
are deleted with it. A layer's name is 1–64 characters, without leading/trailing whitespace, control characters or `/`.
Reading needs view access to the map; writing needs the same permission as uploading a version (global `can_create` or
per-map `can_edit`, or owning the map). Layers of a map mirrored from a sync remote are read-only (`409`) and are synced
from the remote along with everything else — regardless of the remote's "sync geo objects" setting.

```sh
# list a version's layers (metadata only)
curl localhost:8085/maps/<uuid>/version/<version>/layers -H "Authorization: Bearer <token>"

# create or replace a layer: the body is the GeoJSON document (at most 32 MiB)
curl -X PUT localhost:8085/maps/<uuid>/version/<version>/layers/routes -H "Authorization: Bearer <token>" \
  --data-binary @routes.geojson

# fetch a layer's GeoJSON
curl localhost:8085/maps/<uuid>/version/<version>/layers/routes -H "Authorization: Bearer <token>"

# delete
curl -X DELETE localhost:8085/maps/<uuid>/version/<version>/layers/routes -H "Authorization: Bearer <token>"
```

The body must be a JSON object whose top-level `type` is a GeoJSON type (`FeatureCollection`, `Feature` or a geometry
type); nothing deeper is validated. Layers are not part of a version's archive/download.

### Users API

Admin-only (`is_admin`) CRUD for managing accounts. Response objects never include the password hash.

```sh
# list users
curl localhost:8085/users -H "Authorization: Bearer <token>"

# create a user
curl -X POST localhost:8085/users -H "Authorization: Bearer <token>" \
  -d '{"username":"alice","password":"changeme","canCreate":true,"canEdit":true,"canDelete":false,"canViewAll":false,"isAdmin":false}'

# update permissions (and optionally password — omit/empty to leave it unchanged)
curl -X PUT localhost:8085/users/alice -H "Authorization: Bearer <token>" \
  -d '{"canCreate":true,"canEdit":true,"canDelete":true,"canViewAll":true,"isAdmin":false,"password":"newpassword"}'

# delete a user (you cannot delete your own account this way)
curl -X DELETE localhost:8085/users/alice -H "Authorization: Bearer <token>"
```

`PUT` always replaces every permission flag (they're not optional/partial); `password` is the one optional field,
left unchanged when omitted or empty.

### Realtime events (WebSocket)

`GET /ws` upgrades to a WebSocket over which the server pushes a notice whenever an entity changes, so a client
(the built-in UI uses it) can refresh instead of polling. The socket is send-only: a client that sends data is
disconnected.

A browser can't set an `Authorization` header on a WebSocket, so pass the token as `?token=` (any login or API-key
token works). The token is checked once, when the connection opens; reconnect after renewing the session.
Connections must be same-origin (the request's `Origin` must match its `Host`; clients that send no `Origin`, such
as `websocat`, are fine).

```sh
websocat "ws://localhost:8085/ws?token=<token>"
```

Each message is a JSON object carrying identifiers only, never the entity itself. Fetch the data through the normal
endpoint, which applies the usual permission checks:

```json
{"type":"change","entity":"geo_object","action":"update","id":"<uuid>","mapId":"<uuid>","version":"3"}
{"type":"resync"}
```

- `entity` is one of `map`, `map_version`, `map_version_layer`, `map_alias`, `map_owner`, `map_permission`,
  `group_map_permission`, `geo_object`, `user`, `group`, `api_key`, `api_key_scope`, `mcp_token`, `sync_remote`, `audit_log`;
  `action` is `create`, `update`, `delete`, `grant`, `revoke`, `upload`, `copy`, `trigger`, or `sync` (a change
  mirrored in by a [sync](#synced-maps) worker; sent once per changed map/version, not per object). `mapId` and
  `version` are present where they apply.
- `{"type":"resync"}` means the client fell behind and notices were dropped; refetch everything you show. Do the
  same after every reconnect, since notices sent while disconnected are not replayed.
- Notices are filtered per connection: map-related ones reach only users who can view that map (owner, visible to
  all, or a global/per-map grant; API keys also need the map in their scope), and the user who is the target of a
  permission grant or revoke (or, for a group grant, its members) also hears of it. `user`, `group`, `api_key`,
  `api_key_scope`, `sync_remote` and `audit_log` notices go to admins only; `mcp_token` notices go to the token's
  owner and admins. One exception: a `map` `delete` notice
  goes to every connected user (it carries only the deleted map's id), since the map can no longer be checked.
- A map that is switched to private is not pushed to users who just lost access to it; their next fetch returns 403.
- Behind a reverse proxy, forward the `Upgrade` and `Connection` headers and allow long-lived connections.

### MCP server

`/mcp` is a [Model Context Protocol](https://modelcontextprotocol.io) server (Streamable HTTP, stateless), so AI
agents can work with what's on the server. Its tools cover maps and their content, in three areas:

| Area | Read (`list_*`, `get_*`) | Write | Delete |
| --- | --- | --- | --- |
| maps | `list_maps` (filters: `name`, `createdBy`, `visibleToAll`, `anonymousAllowed`), `get_map`, `get_map_owner`, `list_map_versions`, `get_map_version_bounds`, `list_map_aliases`, `get_map_alias` | `update_map`, `set_map_owner`, `set_map_alias` | `delete_map`, `delete_map_version` (admins only), `delete_map_alias` |
| layers | `list_layers`, `get_layer` | `put_layer`, `set_layer_color` | `delete_layer` |
| geo objects | `list_geo_objects` (same filters as the REST endpoint), `get_geo_object`, `list_geo_object_groups` | `create_geo_object`, `update_geo_object`, `put_geo_object_group`, `set_geo_object_group_color` | `delete_geo_object`, `delete_geo_object_group` |

`create_map` and `copy_map` make new maps. Uploading versions, downloading archives and managing map permissions
stay REST-only. Tools that take a `version` accept a number, an alias or `current` (the default). `update_map` and
`update_geo_object` replace every field, like the REST `PUT`s behind them.

Each tool is served by the matching REST endpoint, so the same permission checks apply: an agent can never do more
than the token's user. Results over 2 MiB are refused rather than truncated; narrow the query or fetch large layers
through the REST API. Request bodies are capped at 1 MiB, which also limits `put_layer`.

MCP clients send a fixed header, so `/mcp` takes long-lived **MCP tokens**, and nothing else: login, API-key and
OIDC tokens get a 401. Each user creates their own under *Account → MCP tokens* in the UI (or with the API below),
optionally with an expiry. An MCP token acts as its owner, but only within the **grants** it was created with, and
those default to nothing:

- `maps`, `layers`, `geoObjects`: `read`, `write` and `delete` access to each area of tools above. Write and
  delete each imply read.
- `createMaps`: allows `create_map`, and `copy_map` together with read access to maps.
- `allMaps`, or else `mapIds`: the maps the token reaches, out of those its owner can see. A map the token
  creates or copies is added to its `mapIds`.

Grants can't be changed later; create a new token for different access. Every tool is listed to every token, but
calling one without the grant it needs returns a tool error that names the missing grant. MCP tokens work on `/mcp`
only: the REST API rejects them, so a leaked token exposes no more than its grants. The server stores only a hash;
the token is shown once. `/mcp` accepts MCP tokens in the `Authorization` header only, never as `?token=`.

Tokens created before grants existed are revoked on the first startup of a version with grants, since grants can't
be derived from what they could do before; create new ones.

```sh
# create one that can read one map and edit its geo objects (expiresAt is optional;
# without it the token is valid until revoked)
curl -X POST localhost:8085/mcp-tokens -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"name":"claude-laptop","expiresAt":"2027-10-01T00:00:00Z",
       "grants":{"maps":{"read":true},"geoObjects":{"write":true},"mapIds":["<map uuid>"]}}'
# -> {"id":"...","name":"claude-laptop","hint":"tsmcp_…a1B2","grants":{...},...,"token":"tsmcp_..."}

claude mcp add --transport http tileserve http://localhost:8085/mcp --header "Authorization: Bearer tsmcp_..."

# list and revoke your tokens
curl localhost:8085/mcp-tokens -H "Authorization: Bearer $TOKEN"
curl -X DELETE localhost:8085/mcp-tokens/<id> -H "Authorization: Bearer $TOKEN"
```

Token management needs a login (or OIDC) token: API keys and MCP tokens can't create or list MCP tokens. A user holds
at most 25 active tokens. Admins can list and revoke any user's tokens via `GET`/`DELETE
/users/{username}/mcp-tokens[/{id}]`. Deleting a user deletes their tokens.

## OpenID Connect login

Set all four of `-oidc-issuer-url`/`OIDC_ISSUER_URL`, `-oidc-client-id`/`OIDC_CLIENT_ID`,
`-oidc-client-secret`/`OIDC_CLIENT_SECRET`, and `-oidc-redirect-url`/`OIDC_REDIRECT_URL` to enable SSO login
alongside password login (they must all be set together, or not at all). `oidc-redirect-url` must exactly match
what's registered with the provider, e.g. `https://tiles.example.com/login/oidc/callback`.

When enabled, `GET /login/oidc` starts the provider's login flow and `GET /login/oidc/callback` completes it; both
the `/login` and `/ui/` pages show a "Sign in with SSO" button once `GET /auth/methods` reports `oidc: true`. The
first login as a given subject (`sub` claim) auto-creates a local account (linked to that subject for future
logins) with no permissions at all — grant it whatever access is appropriate via the Users tab in `/ui/` or the
`/users` API.

To have signing out at the provider sign users out here too, register
`https://tiles.example.com/login/oidc/backchannel-logout` with the provider as the client's back-channel logout URL
([OpenID Connect Back-Channel Logout 1.0](https://openid.net/specs/openid-connect-backchannel-1_0.html); in Keycloak,
"Backchannel logout URL" in the client settings). The provider must be able to reach that URL directly. When a
user's session at the provider ends, the provider posts a signed logout token there, and every matching session here
is ended: its refresh tokens are rejected at once and its login tokens within about 15 seconds. If the provider sends
a session id (`sid` claim, e.g. Keycloak's "Backchannel logout session required"), only the sessions signed in under
that provider session end; otherwise all of the user's sessions do. Login tokens issued before upgrading to a version
with back-channel logout aren't tied to a session and stay valid until they expire, at most an hour later.

Set `-oidc-admin-group`/`OIDC_ADMIN_GROUP` to a value of the `groups` claim (e.g. `tileserve-admins`) to make every
member of that IdP group an admin. On startup the group linked to that claim value is created if needed and given
admin, and since group membership is re-synced from the claim on every login, users added to or removed from the
group at the IdP gain or lose admin at their next login. Unticking admin on that group in the UI only lasts until the
next restart. This also applies to accounts authenticating with access tokens that carry a `groups` claim.

### Using OIDC access tokens with the API

Set `-oidc-access-token-audience`/`OIDC_ACCESS_TOKEN_AUDIENCE` to let API clients send a JWT access token directly as
`Authorization: Bearer <access token>`, without going through `/login/oidc` first. It takes a comma-separated list;
a token is accepted if its `aud` contains at least one of them — e.g. the client id, or a dedicated API audience
configured at the provider (for Keycloak, add an "Audience" mapper to the client scope).

Tokens are trusted from the login provider above (if configured) and from every issuer listed in
`-oidc-access-token-issuers`/`OIDC_ACCESS_TOKEN_ISSUERS` (comma-separated issuer URLs, each discovered at startup via
its `/.well-known/openid-configuration`). Additional issuers work without OIDC login being configured at all. A
token must name one of these issuers in `iss`, be signed with one of that issuer's published keys (its JWKS), and be
unexpired; ID tokens are rejected.

The token's subject resolves to a local account the same way a browser login does, auto-provisioning one on first
use. Accounts are keyed by `sub` alone, not by issuer, so the same subject arriving via the login provider or any
additional issuer is one account. **Only trust issuers that share one subject namespace** (e.g. the same identity
provider reachable under several issuer URLs): any trusted issuer can act as any account whose `sub` it can put
into a token. Group membership is
synced from the token's `groups` claim only if the access token carries one. Opaque (non-JWT) access tokens are not
supported.

Accounts created before subject-only matching (when the same subject arriving via two issuers got two accounts) are
merged into the oldest one on startup, and each merge is logged. The surviving account takes over the other's owned
maps, API keys, MCP tokens and sessions, and gets the union of both accounts' permissions: per-map grants, group memberships, and
global flags (including admin). Attribution fields such as `createdBy` and audit log actors keep the old username.

## Upgrading from a release with LDAP login

LDAP login has been removed; sign in with a local password or OIDC instead. On the first start after upgrading, the
`users.ldap_dn` and `groups.ldap_group_dn` columns are dropped. Before that, members are removed from groups that were
linked to an LDAP group (membership is only ever set at login, so nothing would keep it current anymore), and the
sessions of accounts created by LDAP login are ended. Those accounts and their groups are kept: set a password for an
account or delete it, and relink a group to an OIDC claim or delete it. API keys registered by such an account keep
working until they are revoked.

## Upgrading to UUIDv7 ids

New ids are UUIDv7s, which keep the primary key indexes time-ordered. Existing rows keep their ids. A new API key must
be registered under a UUIDv7 (`POST /users/{username}/api-keys` rejects any other version with `400`); the UI fills
in a fresh one. Keys registered earlier keep working.

A sync client signs in to its remotes with its server UUID (`server.uuid` in the keys directory, also shown as
`serverUuid` by `GET /version`) as its API key id. Instances that predate UUIDv7 have a random v4 server UUID, which
couldn't be registered anymore, so on the first start after upgrading it is replaced with a UUIDv7 and a warning naming
the old and new id is logged. **Sync from every remote then fails until an admin there registers this server's public
key again under the new id** (and revokes the key with the old one).

## Config

Set via flags or matching env vars (`-data-root`/`DATA_ROOT`, `-jwt-secret`/`JWT_SECRET`, `-db-dsn`/`DATABASE_URL`,
`-seed-username`/`SEED_USERNAME`, `-seed-password`/`SEED_PASSWORD`, `-port`/`PORT`, default port `8085`,
`-instance-name`/`INSTANCE_NAME` (optional display name, shown in the UI header/tab title and `GET /version`),
`-anonymous-disabled`/`ANONYMOUS_DISABLED`, `-anonymous-allowed-subnets`/`ANONYMOUS_ALLOWED_SUBNETS`,
`-trusted-proxies`/`TRUSTED_PROXIES` (see "Anonymous tile access" above; the trusted client IP is also what login
attempts are rate-limited by), `-cors-allowed-origins`/`CORS_ALLOWED_ORIGINS` (comma-separated origins allowed to call the API
from a browser on another site, e.g. `https://app.example.com`, or `*` for any; empty, the default, disables CORS;
`/login*`, `/refresh`, `/auth/methods` and `/ui/` never get CORS headers; the same origins may also open the `/ws`
WebSocket, which otherwise only accepts same-origin connections), plus the `-oidc-*` settings above).
`jwt-secret` and `db-dsn` are required.

The pre-built version archives (`<data-root>/archives/<uuid>_<version>.zip`) are private to the server's user by
default. To let another local user read them, for example a backup job or a web server that serves the zips directly,
set `-archive-file-mode`/`ARCHIVE_FILE_MODE` (octal, default `0600`) and `-archive-dir-mode`/`ARCHIVE_DIR_MODE` (octal,
default `0750`) for the `archives` directory, e.g. `0644` and `0755`. Only permission bits are accepted. New archives
from uploads, map copies and sync get the configured mode. At startup, the directory and every existing archive are
switched to it too, so a change also covers archives stored before it.

## Docker

```sh
docker build -t tileserve-go .
docker run -p 8085:8085 \
  -e JWT_SECRET=changeme \
  -e DATABASE_URL="postgres://user:pass@db:5432/tileserve?sslmode=disable" \
  -e SEED_USERNAME=admin -e SEED_PASSWORD=changeme \
  -v /path/to/data:/data tileserve-go
```
