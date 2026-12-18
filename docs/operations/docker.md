# Docker

```sh
docker build -t tmd-tiles .
docker run -p 8085:8080 \
  -e DATABASE_URL="postgres://user:pass@db:5432/tiles?sslmode=disable" \
  -e OIDC_ISSUER=https://idp.example.com/application/o/tiles/ -e OIDC_CLIENT_ID=tiles \
  -e KEYS_DIR=/keys -v /path/to/keys:/keys \
  -v /path/to/data:/data tmd-tiles
```

Released images are at `ghcr.io/nils-witt/tmd-tiles`. The image keeps the tiles in the `/data` volume
(`DATA_ROOT=/data`) and listens on 8080. Its `HEALTHCHECK` runs `tiles healthcheck`, which checks whether the local
server on `HTTP_ADDR` is up (`GET /health`). The server also serves `/ready` (it reaches its database) and
`/api/status` (version, commit, build time, instance), both from tmd-kit and without a token.

In production, run it behind a [reverse proxy](../external/reverse-proxy.md) and see [Database, secrets and keys](../configuration/database.md). The TMD root repository's `compose.yaml` runs it with the rest of the stack.
