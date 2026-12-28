# Reverse proxy

The tile server speaks plain HTTP only and has no rate limiting of its own. In
production it runs behind a reverse proxy that terminates TLS and limits
requests; don't expose its port anywhere else, since every request carries
bearer tokens. It listens on `HTTP_ADDR`, port 8080 by default. This document
lists what that proxy must do. Coming from tileserve-go, see
[Upgrading](../operations/upgrading.md#reverse-proxy) for what changed.

The web UI signs in at the OpenID Connect provider itself (authorization code
flow with PKCE) and sends the provider's access tokens; the server has no
sign-in, callback or refresh routes of its own. The UI's own routes are
`/ui/callback`, where the provider sends the browser back after sign-in, and
`/ui/login`, where it lands after sign-out. Both are served like any other
`/ui/` page.

## Must

- **Terminate TLS** and redirect HTTP to HTTPS. Register the UI's
  `https://<origin>/ui/callback` as the redirect URI and
  `https://<origin>/ui/login` as the post-logout redirect URI of the
  `OIDC_CLIENT_ID` client with your provider.
- **Set `X-Forwarded-Proto: https`.** The server sends
  `Strict-Transport-Security` only when it sees HTTPS, directly or through
  that header.
- **Set `X-Forwarded-For`** (or `X-Real-IP`) to the client address, and pass
  the proxy's address to `TRUSTED_PROXIES`. Without it the
  headers are ignored, and the request log and `ANONYMOUS_ALLOWED_SUBNETS`
  see only the proxy.
- **Allow uploads up to `MAX_UPLOAD_BYTES`**, by default 5 GiB
  (`client_max_body_size 5g` in nginx). Tile
  zips are uploaded in one request to `POST /maps/{id}/upload`; raise the read
  timeout of the proxy so a slow upload is not cut off. The resumable upload
  (`/maps/{id}/uploads/…`, which the tile generator uses) sends at most 32 MiB
  per request instead. It needs `PATCH` passed through, and the
  `Upload-Offset` request header and the `Location`, `Upload-Offset`,
  `Upload-Length` and `Upload-Expires` response headers left alone.
- **Pass WebSocket upgrades on `/ws`** with a long idle timeout (e.g. 1 h).
- **Keep the query string out of your access log** for `/ws` and the tile
  paths (`/maps/{id}/version/{version}/…`). A browser can't send an
  `Authorization` header on a WebSocket, so the web UI puts its access token
  in `?token=`, and map clients do the same with API tokens
  (`tmd_tiles_api_…`) in tile URLs. The server leaves the query out of its
  own request log. MCP tokens (`tmd_tiles_mcp_…`) are only accepted in the
  `Authorization` header, on `/mcp`.
- **Pass `/api/tokens`, `/api/mcp-tokens` and `/api/service-accounts/`** to
  the server like the rest of the API: they are tmd-kit's token routes (the
  same in every TMD service), and the UI manages tokens there.
- **Keep the `Content-Security-Policy` the server sends on `/ui/`**. It allows
  the UI to connect only to this origin and to the provider's (`OIDC_ISSUER`
  and the token endpoint it publishes), which the UI needs to sign in and
  renew its token.
- **With `INSTANCE_ROLE`, pass `/api/replica/` through** with its
  `Authorization` and `Range` headers, a read timeout above 30 s (`/batches`
  waits for changes), and no authentication, response size limit or buffering
  to disk of the proxy's own: whole tile archives go through it. The
  [caches](../operations/caches.md) sign their requests.
- **Preserve `Host`, pass `OPTIONS` through, and add no `Access-Control-*`
  headers**: the server answers CORS itself (`CORS_ALLOWED_ORIGINS`).
- **Never pass `PROXY_AUTH_HEADER` from a client.** With it set, every proxy
  in `TRUSTED_PROXIES` must set that header itself (the mTLS proxy) or clear
  it (`proxy_set_header X-SSL-Client-CN "";`): otherwise anyone can name
  themselves another user. Overwrite it, don't append: a request with the
  header twice names nobody.
- **Rate limit** (below).

## Should

- Forward `/health`, `/ready` and `/api/status`, all without a token (they
  come from tmd-kit, like in every TMD service). Use `GET /health` as the
  health check (`tiles healthcheck` probes it) and `GET /ready` for readiness
  (it fails while the database is unreachable); `/api/status` reports the
  version and instance. Any other unknown path gets the web UI's page with
  status 200, so a probe of a path that isn't one of these tells you nothing.
- Not cache `/ui/`, the API or `/version`. Tiles may be cached by clients;
  don't cache them in the proxy unless the map is anonymous, since access
  depends on the token.

## Rate limiting

The tile server limits nothing itself, and every request with a token costs
database lookups. Limit by client IP, strictest on the routes that need no
token:

| Routes | Limit |
| --- | --- |
| `/login/oidc/backchannel-logout`, `/ui-config`, the `/ws` handshake (no token needed, or checked once) | Strict, e.g. 30 per minute, burst 10 |
| `/api/tokens`, `/api/mcp-tokens`, `/api/service-accounts/` | Strict: people create tokens rarely |
| `/mcp` | Moderate, e.g. 10 per second: AI agents make bursts of calls |
| Everything else, tiles included | Generous, e.g. 50 per second, burst 500: opening a map loads hundreds of tiles at once |

Signing in and renewing tokens happen at your OpenID Connect provider, so
failed attempts are handled there. Configure lockout or throttling there.

## Example (nginx)

A starting point; tune the rates to your traffic:

```nginx
limit_req_zone $binary_remote_addr zone=tiles_auth:10m rate=30r/m;
limit_req_zone $binary_remote_addr zone=tiles_mcp:10m rate=10r/s;
limit_req_zone $binary_remote_addr zone=tiles_api:10m rate=50r/s;
limit_req_status 429;

map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}

server {
    # listen, server_name and TLS settings go here.

    client_max_body_size 5g; # MAX_UPLOAD_BYTES

    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $connection_upgrade;
    proxy_read_timeout 300s;
    proxy_request_buffering off; # stream uploads instead of spooling 5 GiB

    location ~ ^/(ui-config|login/oidc/backchannel-logout)$ {
        limit_req zone=tiles_auth burst=10 nodelay;
        proxy_pass http://tiles:8080;
    }

    location ~ ^/api/(tokens|mcp-tokens|service-accounts)(/|$) {
        limit_req zone=tiles_auth burst=10 nodelay;
        proxy_pass http://tiles:8080;
    }

    location = /mcp {
        limit_req zone=tiles_mcp burst=50 nodelay;
        proxy_pass http://tiles:8080;
    }

    location = /ws {
        limit_req zone=tiles_auth burst=10 nodelay;
        proxy_pass http://tiles:8080;
        proxy_read_timeout 1h;
    }

    location / {
        limit_req zone=tiles_api burst=500 nodelay;
        proxy_pass http://tiles:8080;
    }
}

server {
    listen 80;
    return 301 https://$host$request_uri;
}
```

Set `TRUSTED_PROXIES` to the proxy's address so the request log shows the
real client IP.

With Traefik (as in the TMD compose stack), Traefik sets the forwarded headers
and passes WebSockets itself. Add a `rateLimit` middleware (with a separate,
stricter router for `/ui-config`, the back-channel logout and `/ws`) and raise the entrypoint's
`respondingTimeouts.readTimeout` (Traefik's default of 60 s cuts off large
uploads).

## Client certificates (mTLS)

Universam users who sign in with a client certificate load map overlays
through a proxy that verifies the certificate and names the client, the same
way as at the API and address-serv. The web UI, opened at that proxy's
`/ui/`, signs them in with the certificate too, without the provider:

```nginx
# The CN alone. $ssl_client_s_dn starts with the most specific attribute; a
# subject that doesn't start with a plain CN names nobody.
map $ssl_client_s_dn $ssl_client_cn {
    default "";
    "~^CN=(?<cn>[^,+\x5c]+)(?:[,+]|$)" $cn;
}

server {
    listen 443 ssl;
    server_name mtls.tiles.example.com;
    ssl_verify_client on;
    ssl_client_certificate /etc/nginx/client-ca.pem;

    location / {
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-SSL-Client-CN $ssl_client_cn;  # always overwritten
        proxy_http_version 1.1;                           # WebSockets (/ws)
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;  # the map in the example above
        proxy_read_timeout 300s;
        proxy_pass http://tiles:8080;
    }
}
```

The header carries the bare common name (`alice`), not the subject DN
(`CN=alice,O=Example`), which is not parsed. nginx has no variable for
the CN, hence the `map` (in the `http` block). Don't match `CN=` anywhere in
the subject: another attribute's value may contain it.

Set `PROXY_AUTH_HEADER=X-SSL-Client-CN` and this proxy's address in
`TRUSTED_PROXIES`. List the SPA's origin in `CORS_ALLOWED_ORIGINS` (not `*`),
since the browser sends the certificate with credentialed requests. The SPA
reaches this host as `mtlsTilesBaseUrl`.

- The common name names the account, ignoring case, and the client may do
  everything that account may, admin routes included. A client without an
  account (one is created at the first sign-in with the provider), or whose
  name matches several accounts, gets 401. The `sync` account and service
  accounts are never matched, nor is a user disabled in the directory (with
  `AMQP_URL`) until they sign in at `/ui/` again.
- With `PROXY_AUTH_MATCH=email` the common name is compared with the accounts'
  email addresses instead. The server takes them from the `email` claim of the
  access tokens (not those of `OIDC_READONLY_ISSUERS`), so an account is only
  found after a sign-in with the provider since the upgrade. Every address
  must be unique, and users should not be able to change their own.
- Token management and `/mcp` don't accept certificates. In the web UI,
  managing tokens asks for a sign-in with the provider.
- `/ws` accepts a certificate only from the server's own origin or one listed
  by name in `CORS_ALLOWED_ORIGINS`; `*` doesn't count there. The certificate
  is checked when the connection opens. Pass the client's `Host` on
  unchanged, as above: the origin is compared with it.
- A browser sends the certificate by itself, so a write it sends for another
  site gets 401, unless the site is in `CORS_ALLOWED_ORIGINS`.
- A bearer token in the request wins over the certificate, and a rejected one
  doesn't fall back to it.
