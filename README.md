# TMD-Tiles

`tmd-tiles`, the TMD stack's tile server, is a self-hosted server for versioned map tile pyramids. Upload a zip of
`z/x/y.png` tiles, and the server stores each upload as a new version, serves the tiles over HTTP and lets you attach
geo objects and GeoJSON layers to each version. A web UI is built into the binary, and the data lives in PostgreSQL.

**Documentation: https://nils-witt.github.io/TMD-Tiles/** (the source is in [`docs/`](docs/README.md)): dependencies
and the reverse proxy, environment variables, runtime configuration, the web UI and API, operations and development.

To report a vulnerability, see [SECURITY.md](SECURITY.md).

## Quick start

The UI is embedded with `go:embed`, so build it before building the Go binary (Node 26):

```sh
npm --prefix frontend ci && npm --prefix frontend run build
DATABASE_URL="postgres://user:pass@localhost:5432/tiles?sslmode=disable" \
DATA_ROOT=./data HTTP_ADDR=:8085 \
OIDC_ISSUER=https://idp.example.com/application/o/tiles/ \
OIDC_CLIENT_ID=tiles \
ADMIN_GROUP=tmd-admins \
  go run ./cmd/tiles
```

`compose.yaml` provides a matching PostgreSQL. The example connection strings use `sslmode=disable`, which only suits
a local database; see [Database, secrets and keys](https://nils-witt.github.io/TMD-Tiles/#/configuration/database). OpenID Connect is the only way to sign in, so
the server refuses to start without `OIDC_ISSUER` and `OIDC_CLIENT_ID`, and it reaches the provider at startup.
Each account is created the first time its access token is used, with no permissions. To get a first admin, set
`ADMIN_GROUP` to a groups claim value: its members become admins with their next token. Then [set up the provider](https://nils-witt.github.io/TMD-Tiles/#/external/oidc-provider), open
http://localhost:8085/ui/ and sign in.

## License

Copyright (C) 2026 Nils Witt

This program is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation, version 3 of the License.

This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for more details.

You should have received a copy of the GNU General Public License along with this program. If not, see <https://www.gnu.org/licenses/>. The full text is in [LICENSE](LICENSE) and [COPYING](COPYING).
