# OpenID Connect provider

OpenID Connect is the only way to sign in. The web UI signs in at the provider itself and sends the provider's access tokens; the server has no sign-in, callback or refresh routes of its own.

## Setting up the provider

Register `OIDC_CLIENT_ID` as a **public** client (no secret) for the authorization code flow with PKCE:

- redirect URI `<origin>/ui/callback` and post-logout redirect URI `<origin>/ui/login`, e.g. `http://localhost:8085/ui/callback` and `http://localhost:8085/ui/login`;
- the scopes in `OIDC_SCOPES` (default `openid profile email offline_access`); `offline_access` gets the refresh token the UI renews its access token with, without it the UI signs out when the access token expires;
- access tokens that are JWTs with the client ID in `aud` (or set `OIDC_AUDIENCE` to what they carry), ideally with the groups claim (`OIDC_GROUPS_CLAIM`);
- the claims `scope` and `azp` (or `client_id`) in them, which tell them apart from ID tokens: Authentik sends `scope` since 2025.10;
- a lifetime of at most `OIDC_MAX_TOKEN_LIFETIME` (24 hours), and `auth_time` in them, which issuing API and MCP tokens asks for (`TOKEN_LOGIN_MAX_AGE`);
- the UI's origin allowed to call the token endpoint (CORS; Authentik allows the redirect URIs' origins, Keycloak needs it under "Web origins");
- optionally `<origin>/login/oidc/backchannel-logout` as the back-channel logout URI.

## Accounts and groups

Each account is created the first time its access token is used, with no permissions. Group membership follows the groups claim, and the audit log records the changes. Members of `ADMIN_GROUP` are admins, and may issue tokens for service accounts.

## Other applications' tokens

| Variable | Access |
|---|---|
| `OIDC_TRUSTED_ISSUERS` | Full access, for tokens issued for `OIDC_AUDIENCE` |
| `OIDC_READONLY_ISSUERS` | GET and HEAD only, for any audience, never on admin routes or token management. In the TMD stack, Universam's (the SPA's) issuer |

## Back-channel logout

A logout token the provider sends to `/login/oidc/backchannel-logout` revokes the user's access tokens issued before it. With `AMQP_URL`, the logout is shared with the other TMD services, and theirs are applied here. A logout is remembered for `OIDC_LOGOUT_RETENTION`.
