# Database, secrets and keys

The Quick start and `compose.yaml` are for local development: plain HTTP, a database without TLS and example passwords. For a real deployment, also take care of the following.

## Database

- Connect over TLS and verify the server, e.g.
  `postgres://tiles:...@db.example.com:5432/tiles?sslmode=verify-full&sslrootcert=/etc/ssl/db-ca.pem`.
  `sslmode=disable` is only for a database on the same host or a private container network.
- Give the tile server its own database and user. It migrates its tables at every start (goose, recorded in
  `goose_db_version`; tmd-kit's token tables in `tmd_kit_tokens_goose_db_version`), so the user needs to own that
  database. It needs no superuser rights.

## Secrets and keys

- Pass secrets (`DATABASE_URL`, `ADDRESS_TOKEN`, `SERVICE_DISCOVERY_SECRET`, `AMQP_URL`) through the
  environment or your orchestrator's secret store, not on the command line, where other local users can see them in
  the process list.
- `<keys-dir>` holds this server's identity: `server.key` (its private key, which sync remotes trust),
  `server.pub` and `server.uuid`. Only the server's user should be able to read it, so keep it outside
  `<data-root>`. In the image, `KEYS_DIR` defaults to `/data/keys`, inside the data volume; set it to a volume of
  its own.
