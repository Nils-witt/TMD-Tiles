# Dependencies

| Dependency | Required | Used for |
|---|---|---|
| PostgreSQL | yes | Maps, versions, layers, geo objects, users, permissions, tokens, audit log ([Database](../configuration/database.md)) |
| Disk (`DATA_ROOT`, `KEYS_DIR`) | yes | Tile files and archives; the server's key pair and UUID |
| OpenID Connect provider (e.g. Authentik) | yes | The only way to sign in; optionally access tokens of other apps ([OpenID Connect provider](oidc-provider.md)) |
| RabbitMQ | no | Back-channel logouts shared with the other TMD services, disabled users, service discovery |
| [TMD-Address](https://github.com/Nils-witt/TMD-Address) (address-serv) | no | Address suggestions in the geo object forms and the per-map address sync ([Address server](../runtime/address-server.md)) |
| Other tile server instances | no | Sync remotes ([Sync between instances](../runtime/sync.md)) |
| A reverse proxy | in production | TLS, forwarded headers, upload size, rate limiting ([Reverse proxy](reverse-proxy.md)) |

The packages every TMD service shares come from [tmd-kit](https://github.com/Nils-witt/TMD-Kit) (`nilswitt.dev/tmd-kit`): build info, logging, the health endpoints, OIDC token verification, back-channel logouts, static API and MCP tokens, user events and service discovery.

## RabbitMQ

With `AMQP_URL` set, the server:

- publishes the back-channel logouts it receives to the fanout exchange `oidc.logout`, and applies those the other services receive, from its durable queue `oidc.logout.tiles`;
- consumes the users the API disables (fanout exchange `tmd.users`, durable queue `tmd.users.tiles`) and revokes their API and MCP tokens;
- with `SERVICE_DISCOVERY_SECRET`, announces itself on the topic exchange `tmd.services` and finds address-serv there.

Without it, logouts stay on this server, and disabled users' tokens and client certificates keep working until their account is deleted here.

## Universam

In the TMD stack, Universam's SPA ([TMD-SPA](https://github.com/Nils-witt/TMD-SPA)) loads its map overlays from this server with its own OIDC access tokens. List the SPA's issuer in `OIDC_READONLY_ISSUERS` and its origin in `CORS_ALLOWED_ORIGINS`; the map permissions decide who sees which overlay.

Its [screens](../user/api.md#screens) have no user signed in. They come with tokens of Universam's API, which this server accepts with `SCREEN_KEYS_URL`. It asks the API for its key when the first such token arrives, not at startup.
