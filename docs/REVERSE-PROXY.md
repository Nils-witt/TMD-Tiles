# Reverse proxy

The tile server speaks plain HTTP only and has no rate limiting of its own. Put
it behind a reverse proxy that terminates TLS and limits requests, and don't
expose its port anywhere else: every request carries bearer tokens, and the
OIDC callback hands a fresh token pair to the browser.

## Must

- **Terminate TLS** and redirect HTTP to HTTPS. Register an `https://`
  `-oidc-redirect-url` with your provider.
- **Set `X-Forwarded-Proto: https`.** The server sends
  `Strict-Transport-Security` and marks the OIDC sign-in cookies `Secure` only
  when it sees HTTPS, directly or through that header.
- **Set `X-Forwarded-For`** (or `X-Real-IP`) to the client address, and pass
  the proxy's address to `-trusted-proxies` (`TRUSTED_PROXIES`). Without it the
  headers are ignored, and the request log and `-anonymous-allowed-subnets`
  see only the proxy.
- **Allow uploads up to 1 GiB** (`client_max_body_size 1g` in nginx). Tile
  zips are uploaded in one request; raise the read timeout of the proxy so a
  slow upload is not cut off.
- **Pass WebSocket upgrades on `/ws`** with a long idle timeout (e.g. 1 h).
- **Preserve `Host`, pass `OPTIONS` through, and add no `Access-Control-*`
  headers**: the server answers CORS itself (`-cors-allowed-origins`).
- **Rate limit** (below).

## Should

- Use `GET /health` as the health check (`tiles healthcheck` probes it) and
  `GET /ready` for readiness (it fails while the database is unreachable).
  `/healthz` still answers like `/health` until it is removed. Forward
  `/api/status` too: it reports the version and instance, without a token.
- Not cache `/ui/`, the API or `/version`. Tiles may be cached by clients;
  don't cache them in the proxy unless the map is anonymous, since access
  depends on the token.

## Rate limiting

Every request with a token costs database lookups. Limit by client IP, and be
strictest on the endpoints that need no token:

- `/refresh`, `/login/oidc`, `/login/oidc/callback`,
  `/login/oidc/backchannel-logout` and the `/ws` handshake: a few requests per
  minute per IP is plenty
- `/mcp`: AI agents make bursts of calls, so give it a moderate limit
- everything else, tiles included: opening a map loads hundreds of tiles at
  once, so allow a large burst

Failed sign-in attempts are handled by your OpenID Connect provider. Configure
lockout or throttling there.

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

    client_max_body_size 1g; # the upload limit

    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $connection_upgrade;
    proxy_read_timeout 300s;
    proxy_request_buffering off; # stream uploads instead of spooling 1 GiB

    location ~ ^/(refresh|login/oidc|login/oidc/callback|login/oidc/backchannel-logout)$ {
        limit_req zone=tiles_auth burst=10 nodelay;
        proxy_pass http://tiles:80;
    }

    location = /mcp {
        limit_req zone=tiles_mcp burst=50 nodelay;
        proxy_pass http://tiles:80;
    }

    location = /ws {
        limit_req zone=tiles_auth burst=10 nodelay;
        proxy_pass http://tiles:80;
        proxy_read_timeout 1h;
    }

    location / {
        limit_req zone=tiles_api burst=500 nodelay;
        proxy_pass http://tiles:80;
    }
}

server {
    listen 80;
    return 301 https://$host$request_uri;
}
```

Set `-trusted-proxies` to the proxy's address so the request log shows the
real client IP.

With Traefik (as in the TMD compose stack), Traefik sets the forwarded headers
and passes WebSockets itself. Add a `rateLimit` middleware (with a separate,
stricter router for the sign-in paths) and raise the entrypoint's
`respondingTimeouts.readTimeout` (Traefik's default of 60 s cuts off large
uploads).

## Client certificates (mTLS)

The tile server has no client certificate header of its own. To let Universam
users who sign in with a client certificate load map overlays, the mTLS proxy
must authenticate them to the tile server itself, e.g. by setting
`Authorization: Bearer tsapi_…` with an API token of a dedicated user that can
read the overlay maps. The SPA reaches that proxy as `mtlsTilesBaseUrl`.
