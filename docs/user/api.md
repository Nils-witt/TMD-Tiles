# API, tokens and MCP

The REST API is described by [`openapi.yaml`](https://github.com/Nils-witt/TMD-Tiles/blob/main/internal/delivery/http/docs/openapi.yaml), which a running server serves at `/openapi.yaml`. [`API.http`](https://github.com/Nils-witt/TMD-Tiles/blob/main/API.http) has example requests.

## Ways to authenticate

| Credential | For | Notes |
|---|---|---|
| OIDC access token of `OIDC_ISSUER` | The web UI and signed-in clients | Full access per the user's permissions |
| Access token of an `OIDC_TRUSTED_ISSUERS` issuer | Other applications | Full access, for `OIDC_AUDIENCE` |
| Access token of an `OIDC_READONLY_ISSUERS` issuer | Other applications, e.g. Universam's SPA | GET and HEAD only |
| Client certificate, verified by an mTLS proxy | Universam's certificate users | Everything the account may do, except token management and `/mcp`; needs `PROXY_AUTH_HEADER` ([Client certificates](../external/reverse-proxy.md#client-certificates-mtls)) |
| API key (RS256 JWT) | Sync and automation | Registered by an admin, can be limited to maps and versions ([Users, groups and permissions](../runtime/README.md#api-keys)) |
| API token `tmd_tiles_api_…` | Scripts and map clients | `Authorization: Bearer` or `?token=` |
| Screen token (JWT signed by Universam's API) | [Screens](#screens) | GET and HEAD on the maps it names, `Authorization` header only; needs `SCREEN_KEYS_URL` |
| MCP token `tmd_tiles_mcp_…` | AI agents on `/mcp` | `Authorization` header only |

## API tokens

Long-lived tokens from tmd-kit, the same in every TMD service. Each belongs to a user and acts with that user's permissions, except on admin-only routes and token management. Create your own on the **API tokens** page (`/api/tokens`). Members of `ADMIN_GROUP` also issue them for service accounts (`service:<name>`, `/api/service-accounts/{name}/tokens`), accounts of their own that admins grant permissions like any other. Issuing one needs a sign-in at the provider within `TOKEN_LOGIN_MAX_AGE` (15 minutes), so a stolen access token is not enough: otherwise the answer is 403 with the type `urn:universam:problem:login-required`, and the client signs in again with `prompt=login`. A token is valid for `TOKEN_MAX_LIFETIME` (a year) at most, which is also what one without an `expires_at` gets; a later one is a 400. The lists say what applies in `max_lifetime_seconds` (null: no limit) and `login_required`. The tokens of a user disabled in the directory are revoked (with `AMQP_URL`), and so are those of a deleted account.

## Screens

A screen is a browser that shows Universam's dashboard without a user signed in. An operator sends it a map view, and the API signs it a token, valid 10 minutes, that names the operator and the maps of that view. With it, a screen reads `GET /maps` (which lists only those maps), and the tiles, bounds, layers and geo objects of their versions. Every other route answers 403, archives and permissions included.

The token grants nothing itself: the operator must see the map now, with an account that is not disabled here. The API's docs describe [screens](https://github.com/Nils-witt/TMD-API/blob/main/docs/user/screens.md).

## MCP

`/mcp` lets AI agents read and edit maps, layers and geo objects. Create a token on the **MCP tokens** page. Each token is limited to the scopes it was created with: read, write or delete access per area (`maps:read`, `layers:write`, `geo-objects:delete`, …), `maps:create`, and the maps it reaches (`map:<uuid>` or `maps:*`). `GET /api/mcp-tokens/scopes` lists them. A token never gets more than its owner may.

## Realtime

The `/ws` WebSocket pushes change notices, filtered by permission, so clients can refresh without polling. A browser can't send an `Authorization` header there, so it passes its token as `?token=`, or none when it presents a client certificate.

## Health

`GET /health`, `GET /ready` and `GET /api/status` (version, commit, build time, instance, and the state of [read-only caches](../operations/caches.md)) answer without a token. `GET /version` reports the server's UUID and whether an address server is available.
