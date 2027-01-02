# Upgrading from tileserve-go

`tmd-tiles` is tileserve-go after the TMD unification: the same server, with the runtime interface, configuration,
sign-in and tokens of the other TMD services. Upgrading from tileserve-go v7.0.0 changes everything below in one
release. Read it all before starting the new image: several steps (the provider, the tokens, the port) must happen in
the same maintenance window.

## Checklist

1. **The database must have run v7.0.0.** An older one is refused; start v7.0.0 on it once first
   ([Versioned migrations](#versioned-migrations)). Coming from password login, see
   [From password login](#from-password-login) too.
2. **Make the provider's client public** and change its redirect URIs ([Sign-in at the provider](#sign-in-at-the-provider)).
3. **Rename and remove environment variables** ([Environment variables](#environment-variables)), and drop every
   command-line flag ([Configuration from the environment only](#configuration-from-the-environment-only)).
4. **Move to port 8080 and `/health`**: the container's port mapping, the reverse proxy, health checks and every
   `SERVICE_URL` ([Port and health check](#port-and-health-check)).
5. **Update the reverse proxy** ([Reverse proxy](#reverse-proxy)).
6. **Issue new API and MCP tokens** to every user, script, map client, AI agent and the mTLS proxy
   ([Tokens](#tokens)).

Everyone signs in again once after the upgrade.

## Environment variables

The old names are not read. The server logs a warning naming each one still set, and it refuses to start when a
required variable is missing or a value is invalid.

| Before | Now |
| --- | --- |
| `PORT` (bare port, default `80`) | `HTTP_ADDR` (`host:port`, default `:8080`); a bare port stops the server |
| `ADDRESS_SERVER_URL` | `ADDRESS_URL` |
| `ADDRESS_SERVER_TOKEN` | `ADDRESS_TOKEN` |
| `ADDRESS_SERVER_ALLOW_HTTP` | `ADDRESS_ALLOW_HTTP` |
| `OIDC_ISSUER_URL` | `OIDC_ISSUER` |
| `OIDC_CLIENT_ID` | `OIDC_CLIENT_ID` (now a public client) |
| `OIDC_ACCESS_TOKEN_AUDIENCE` | `OIDC_AUDIENCE`, defaulting to `OIDC_CLIENT_ID`; a single audience |
| `OIDC_ACCESS_TOKEN_ISSUERS` | `OIDC_TRUSTED_ISSUERS`, or `OIDC_READONLY_ISSUERS` for issuers that only read |
| `OIDC_ADMIN_GROUP` | `ADMIN_GROUP` |
| `OIDC_CLIENT_SECRET`, `OIDC_REDIRECT_URL` | removed |
| `JWT_SECRET`, `SESSION_MAX_LIFETIME`, `SESSION_IDLE_TIMEOUT` | removed |

New are `OIDC_SCOPES`, `OIDC_GROUPS_CLAIM` and `OIDC_DISCOVERY_TIMEOUT`. `LOG_FORMAT` now defaults to `json`. The
meaning of the `ADDRESS_*` variables is unchanged, but address-serv's tokens changed with its own unification: since
its tmd-kit token release, `ADDRESS_TOKEN` is a `tmd_address_api_…` token, and its old `asv_` tokens get 401. Issue
the new token on the address server, for a service account, after upgrading it. With service discovery the tile server
fetches one by itself. Every variable is listed in [Environment variables](../configuration/environment.md).

In the TMD stack, Universam's SPA only reads from the tile server, so its issuer moves to `OIDC_READONLY_ISSUERS`, and
the tile server no longer needs the SPA's audience (`TILES_ACCESS_TOKEN_AUDIENCE` goes from the root deployment).

## Configuration from the environment only

The command-line flags are gone: the server reads only the environment variables in the README's
[Environment variables](../configuration/environment.md), and refuses to start when given any argument other than `healthcheck`.
Move each flag to its variable, e.g. `-db-dsn` to `DATABASE_URL`. A few values are checked more strictly than before:

- `DATABASE_URL` no longer defaults to a local placeholder; it is required.
- Booleans (`ANONYMOUS_DISABLED`, `SYNC_ALLOW_HTTP`, `ADDRESS_ALLOW_HTTP`) accept `true`/`false`, `1`/`0` and
  the like; any other value stops the server, where it used to count as false.
- `OIDC_AUDIENCE` takes a single audience.

For local development the server also reads a `.env` file from its working directory; real environment variables take
precedence.

## Port and health check

The server listens like every TMD service: on port 8080 instead of 80, configured by `HTTP_ADDR`, and its health check
is tmd-kit's `/health` only.

- Update the container's port mapping and every reverse proxy, health check and `SERVICE_URL` that points at port 80
  (e.g. `http://tiles:80` becomes `http://tiles:8080`). The image no longer sets `PORT` and exposes 8080.
- `GET /healthz` is not a route any more: like any unknown path it now gets the web UI's page with status 200, so a
  probe still pointing at it keeps "passing" without telling you anything. Move probes to `GET /health`.
  `/ready` (the database is reachable) and `/api/status` (version, commit, build time, instance) are new, both
  without a token.
- The binary is `tiles` (module `nilswitt.dev/tmd-tiles`), and the image runs `/tiles`. `tiles status` is now
  `tiles healthcheck`, the image's `HEALTHCHECK`, which probes `HTTP_ADDR`. The image name,
  `ghcr.io/nils-witt/tmd-tiles`, is unchanged.
- `GET /version` reports `dev` for an untagged build and the full commit hash.

## Sign-in at the provider

The server no longer signs users in or keeps login sessions: the web UI signs in at the OpenID Connect provider
itself and sends the provider's access tokens. `/login/oidc`, `/login/oidc/callback`, `/refresh` and `/logout` are
gone, and the login session and refresh token tables are dropped at startup, so everyone signs in again once. The
server deletes the `jwt.secret` in `<keys-dir>`. `/login/oidc/backchannel-logout` stays.

At the provider, make the tile server's client public as in the README's
[Setting up the provider](../external/oidc-provider.md):

- no secret, the authorization code flow with PKCE;
- redirect URI `<origin>/ui/callback` instead of `<origin>/login/oidc/callback`, and post-logout redirect URI
  `<origin>/ui/login`;
- access tokens that are JWTs with the client ID in `aud` (or set `OIDC_AUDIENCE` to what they carry), ideally
  with the groups claim;
- `offline_access` allowed (the UI renews its access token with the refresh token), and the UI's origin allowed to
  call the token endpoint (CORS).

## Versioned migrations

The schema is now kept by versioned SQL migrations (goose, recorded in `goose_db_version`) instead of being derived
from the code at every start. The first start adopts an existing database: the baseline migration creates only what
is missing and records itself. It accepts databases that tileserve-go v7.0.0 or later has run on. An older database
stops the server with "the database predates tileserve-go v7.0.0": start v7.0.0 on it once, which applies the last of
the old fix-ups (see [From password login](#from-password-login)), then upgrade. The unused `maps.owner` column is
dropped.

## Tokens

API and MCP tokens now come from tmd-kit, like those of the other TMD services. The old ones (`tsapi_…`, `tsmcp_…`)
are dropped at startup (migration 00003) and answer 401 from then on: every user, script, map client and AI agent
that used one needs a new token, and so does the mTLS proxy that authenticates Universam's certificate users to the
tile server. What changed:

- API tokens are `tmd_tiles_api_…`, MCP tokens `tmd_tiles_mcp_…`. API tokens still work as `?token=`; MCP tokens only
  in the `Authorization` header, and only on `/mcp`.
- The routes are tmd-kit's: `/api/tokens`, `/api/mcp-tokens` (with `/api/mcp-tokens/scopes`) and
  `/api/service-accounts/{name}/tokens`, answering snake_case JSON and RFC 9457 problems. `/api-tokens`,
  `/mcp-tokens` and the admin routes `/users/{username}/api-tokens` and `/users/{username}/mcp-tokens` are gone.
- Managing tokens needs a sign-in with the provider with full access: no token, API key or read-only issuer's
  access token can.
- Tokens an admin issued for a user are gone too. Give such automation a service account instead: members of
  `ADMIN_GROUP` (as the access token's groups claim says) open *Service account tokens* on the users page. A service
  account is an account named `service:<name>`, created without permissions the first time an admin opens its
  tokens, so grant it map rights or group membership before its tokens can read anything.
- An MCP token's grants are scopes now, e.g. `maps:read`, `geo-objects:write`, `maps:create`, `map:<uuid>` or
  `maps:*`, and it needs at least one. The limit of 25 MCP tokens per user is gone.
- With `AMQP_URL`, the tokens of a user the API's directory sync disables are revoked.

## Reverse proxy

[Reverse proxy](../external/reverse-proxy.md) describes the current requirements. Compared with tileserve-go:

- the upstream is port 8080, and health checks use `/health` (or `/ready`);
- pass `/api/tokens`, `/api/mcp-tokens` and `/api/service-accounts/` to the server, and drop any rule for
  `/api-tokens`, `/mcp-tokens`, `/refresh`, `/logout` and `/login/oidc/callback`;
- the strict rate limit for requests without a token covers `/ui-config`, the back-channel logout and the `/ws`
  handshake; `/refresh`, `/login/oidc` and `/login/oidc/callback` are gone;
- keep the query string out of the access log for `/ws` and the tile paths: the web UI sends its access token on
  `/ws` as `?token=`, and map clients put their API tokens in tile URLs.

## Web UI

- The UI is in English only. The language switcher and the German translation are gone, and a language chosen
  earlier (the `i18nextLng` key in local storage) is ignored.
- The icons are Material Symbols (outlined), like the SPA's, instead of MUI's filled icons.
- The sign-in page is `/ui/login`; the UI sends the browser to the provider from there.

## From password login

tileserve-go v7.0.0 removed password login, the seeded `admin` account and `-seed-username`/`-seed-password`. Coming
from an earlier version, start v7.0.0 once before upgrading: it deletes the local accounts (those without an OpenID
Connect identity, apart from the internal `sync` account) and drops the stored password hashes. The maps a local
account owns go to the oldest OpenID Connect admin first. Everything else it held is deleted with it: its map
permissions, group memberships, API keys and API and MCP tokens. If you need any of that, move it to an OpenID Connect
account before upgrading. If no OpenID Connect admin exists yet, local accounts that own maps are kept and logged at
startup; sign in as an admin and restart v7.0.0 to finish. A leftover `<keys-dir>/initial-admin-password` file can be
deleted.

## Screens (after v8.3.1)

New and optional: set `SCREEN_KEYS_URL` to the URL of Universam's API to let its [screens](../user/api.md#screens) load
the maps an operator sends them. Nothing changes without it.

## Upload limit (after v8.3.1)

A tile archive may now be 5 GiB instead of 1 GiB. `MAX_UPLOAD_BYTES` changes the limit; set it to `1073741824` to keep
the old one. Raise the body limit of the reverse proxy too if archives are uploaded in one request
([Reverse proxy](../external/reverse-proxy.md)); the resumable upload still sends at most 32 MiB per request.

## Stricter tokens (after v8.3.1)

- **Access tokens must carry `scope` and `azp`** (or `client_id`), which tells them apart from ID tokens. **With Authentik this needs 2025.10 or later: older versions send no `scope`, and nobody could sign in.** Update Authentik first. The log names the reason once: "a token the OpenID provider signed is refused".
- Access tokens without `iat`, or valid for longer than `OIDC_MAX_TOKEN_LIFETIME` (24 hours), are refused too. Shorten the provider's access tokens rather than raising it.
- `OIDC_LOGOUT_RETENTION` is 48 hours instead of 24, and the server does not start unless it is at least 5 minutes longer than `OIDC_MAX_TOKEN_LIFETIME`. Remove a `24h` you set. Keep it longer than the API's `OFFLINE_PASS_TTL` too.
- Issuing API and MCP tokens needs a sign-in at the provider within the last 15 minutes (`TOKEN_LOGIN_MAX_AGE`); otherwise the answer is 403 (`urn:universam:problem:login-required`). Scripts that issue tokens with a renewed access token stop working. If the provider sends no `auth_time`, set it to `0`.
- New tokens are valid for a year at most (`TOKEN_MAX_LIFETIME`), also without an `expires_at`. Tokens issued before keep their expiry, also if they have none: revoke those you don't need.
- An address whose requests carry more than 60 different rejected credentials in a minute gets 429 (`RATE_LIMIT_AUTH_FAILURES_PER_MINUTE`).
