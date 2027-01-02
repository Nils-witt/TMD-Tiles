# Environment variables

The server reads its configuration from environment variables only; it takes no command-line flags (the one argument
it takes is the `healthcheck` subcommand). The `Config` struct in [`internal/config`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/config) defines them,
and the server refuses to start when a value is missing or invalid, naming the variable. For local development, copy
[`.env.example`](https://github.com/Nils-witt/TMD-Tiles/blob/main/.env.example), which lists every variable, to `.env`: the server (run from the repository root) and
`compose.yaml` read it, and real environment variables take precedence.

At startup the server logs every variable it reads, one `config` record each at level `info`, with its value or the default that applies. Secrets are masked: passwords in URLs, and variables named `*_SECRET`, `*_TOKEN`, `*_PASSWORD` or `*_KEY`, show at most their last five characters.

| Variable | Default | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | required | PostgreSQL connection string |
| `HTTP_ADDR` | `:8080` | Listen address, `host:port`; an empty host listens on every interface |
| `DATA_ROOT` | `./data/overlays` | Directory for tile files and archives (`/data` in the image) |
| `KEYS_DIR` | `./data/keys` | This server's key pair and UUID (used for sync) |
| `INSTANCE_NAME` | – | Display name shown in the UI |
| `LOG_LEVEL` | `info` | Minimum log level: `debug`, `info`, `warn` or `error` |
| `LOG_FORMAT` | `json` | Log output format: `json` or `text` |
| `MAX_UPLOAD_BYTES` | `5368709120` | Largest tile archive a map version may be uploaded as, in bytes (5 GiB), in one request or resumable. At most 17179869184 (16 GiB), the most an archive may unpack to. The data volume needs room for the archive, its unpacked tiles and the rebuilt archive at once |
| `ARCHIVE_FILE_MODE` | `0600` | Permissions of the pre-built version archives, applied at startup |
| `ARCHIVE_DIR_MODE` | `0750` | Permissions of the archive directory, applied at startup |
| `ANONYMOUS_DISABLED` | off | Turn off anonymous tile access server-wide |
| `ANONYMOUS_ALLOWED_SUBNETS` | – | Comma-separated CIDRs allowed to fetch tiles anonymously; empty allows any |
| `TRUSTED_PROXIES` | – | Comma-separated CIDRs or IPs of reverse proxies whose `X-Forwarded-For` and `X-Real-IP` headers are believed for the client IP (request log, anonymous subnets); empty trusts none |
| `PROXY_AUTH_HEADER` | – | Header in which an mTLS proxy passes the client certificate's common name (the CN alone, not the subject DN), e.g. `X-SSL-Client-CN`; such requests act as the account it names ([Client certificates](../external/reverse-proxy.md#client-certificates-mtls)). Only accepted from `TRUSTED_PROXIES`, which is then required; empty turns it off |
| `PROXY_AUTH_MATCH` | `username` | What that common name is compared with, ignoring case: the account's `username` or its `email` address, which the server learns from the `email` claim of the account's access tokens |
| `CORS_ALLOWED_ORIGINS` | – | Comma-separated origins allowed to call the API cross-site, `*` for any (but not with client certificates); empty turns CORS off. `/ui` is always same-origin only |
| `SCREEN_KEYS_URL` | – | Base URL of Universam's API, e.g. `http://api:8080`. Accepts the tokens it signs for its [screens](../user/api.md#screens), checked with the key it serves at `/auth/screen-key`. Use `http://` only on a trusted network: whoever can change the answer can forge tokens. Empty: screens load no protected maps |
| `SYNC_ALLOW_HTTP` | off | Allow sync remotes with a plain `http://` base URL (by default only `https://`) |
| `AUDIT_LOG_RETENTION` | `8760h` | How long audit log entries are kept (365 days); `0` keeps them forever |
| `OIDC_ISSUER` | required | The OpenID Connect provider (issuer URL) the web UI signs in at |
| `OIDC_CLIENT_ID` | required | The public client the web UI signs in with. Also the audience of back-channel logout tokens |
| `OIDC_AUDIENCE` | the value of `OIDC_CLIENT_ID` | The one audience the access tokens of `OIDC_ISSUER` and `OIDC_TRUSTED_ISSUERS` must carry |
| `OIDC_SCOPES` | `openid profile email offline_access` | Space-separated scopes the web UI asks for |
| `OIDC_GROUPS_CLAIM` | `groups` | Claim the group membership and `ADMIN_GROUP` are read from |
| `OIDC_TRUSTED_ISSUERS` | – | Comma-separated issuers of other applications whose access tokens (for `OIDC_AUDIENCE`) get full access |
| `OIDC_READONLY_ISSUERS` | – | Comma-separated issuers whose access tokens, for any audience, may only make GET and HEAD requests, never on admin routes or token management. In the TMD stack, Universam's (the SPA's) |
| `OIDC_DISCOVERY_TIMEOUT` | `15s` | How long the discovery of every issuer at startup may take |
| `OIDC_MAX_TOKEN_LIFETIME` | `24h` | Access tokens valid for longer are refused, as a logout that revokes them would be forgotten too early |
| `OIDC_CACHE_DIR` | – | Keeps the discovery documents and signing keys, so the server starts while the provider can't be reached. On a cache it defaults to `KEYS_DIR/oidc`. Whoever can write there can forge tokens |
| `ADMIN_GROUP` | – | Groups claim value whose members are admins and may issue service account tokens |
| `TOKEN_MAX_LIFETIME` | `8760h` | How long an API or MCP token may be valid (a year), and is without an expiry. `0` allows tokens that never expire |
| `TOKEN_LOGIN_MAX_AGE` | `15m` | How recently a user must have signed in at the provider (`auth_time`) to issue an API or MCP token. `0` does not ask, for a provider that does not say |
| `RATE_LIMIT_AUTH_FAILURES_PER_MINUTE` | `60` | Different credentials of one client address (an IPv6 /64) that may be rejected in a minute, per instance, before it gets 429. Credentials accepted within the last hour still work. Behind a reverse proxy it needs `TRUSTED_PROXIES`. `0` disables |
| `AMQP_URL` | – | RabbitMQ `amqp://user:pass@host:5672/vhost` (or `amqps://`). Shares OIDC back-channel logouts with the other services (the API, address-serv): the logouts this server receives are published, and the ones they receive applied here. Also consumes the users the API disables (fanout exchange `tmd.users`, durable queue `tmd.users.tiles`) and revokes their API and MCP tokens and refuses their client certificates. Empty: logouts stay on this server, and disabled users' tokens and certificates keep working until their account is deleted here |
| `AMQP_LOGOUT_EXCHANGE` | `oidc.logout` | Fanout exchange every service publishes its logouts to; the same everywhere |
| `AMQP_LOGOUT_QUEUE` | `oidc.logout.tiles` | This server's durable queue on that exchange, shared by its replicas |
| `OIDC_LOGOUT_RETENTION` | `48h` | How long a logout is remembered; at least 5 minutes longer than `OIDC_MAX_TOKEN_LIFETIME` and the API's `OFFLINE_PASS_TTL` (the server checks the first only) |
| `SERVICE_DISCOVERY_SECRET` | – | Secret shared by the TMD services (at least 32 bytes). With `AMQP_URL`, this server announces itself on the topic exchange `tmd.services` and, unless `ADDRESS_URL` is set, finds address-serv there and gets an API token from it (renewed at half its lifetime and after a 401). Messages not signed with the secret are ignored. Empty: off |
| `SERVICE_URL` | – | Base URL the other services reach this server at, e.g. `http://tiles:8080`; announced, required with `SERVICE_DISCOVERY_SECRET` |
| `SERVICE_ANNOUNCE_INTERVAL` | `1m` | How often this server announces itself |
| `ADDRESS_URL` | – | Base URL of a [TMD-Address](https://github.com/Nils-witt/TMD-Address) instance. Enables address autocompletion in the geo object forms and the per-map address sync switch; empty disables both, unless service discovery finds the address server |
| `ADDRESS_TOKEN` | – | Static API token (`tmd_address_api_…`) used on the address server; required with `ADDRESS_URL` |
| `ADDRESS_ALLOW_HTTP` | off | Allow a plain `http://` address server URL, configured or found by service discovery (by default only `https://`) |
| `ADDRESS_SYNC_INTERVAL` | `15m` | How often every map with address sync on is pushed in full (at least `1m`); changes are also pushed as they happen |
| `INSTANCE_ROLE` | – | `cloud` or `cache`, in a stack with [read-only caches](../operations/caches.md) |
| `INSTANCE_KEYS_DIR` | – | The API's `KEYS_DIR`, mounted read-only. Required with a role |
| `INSTANCE_API_URL` | – | Where this server reaches the API of its own stack, e.g. `http://api:8080`. Required with a role |
| `CLOUD_URL` | – | The origin of the cloud's tmd-tiles. Required on a cache, like the next two |
| `CLOUD_SERVER_ID` | – | The server ID the cloud's API logs at startup |
| `CLOUD_PUBLIC_KEY_FILE` | – | A PEM file with the public key the cloud's API logs at startup |
| `REPLICA_ALLOW_HTTP` | `false` | Lets a cache follow `http://` URLs, for development: the data crosses the network readable |
| `REPLICA_FILES_MIN_RATE` | `128` | KiB per second below which a cache pauses getting tiles, so that a weak link stays free for the changes; `0` never pauses |

The variables of earlier versions (`PORT`, `ADDRESS_SERVER_*`, `OIDC_ISSUER_URL`, `OIDC_ACCESS_TOKEN_*`,
`OIDC_ADMIN_GROUP`) are not read; the server logs a warning naming each one still set. [Upgrading](../operations/upgrading.md)
lists them with everything else an upgrade from tileserve-go changes. A test (`internal/config/example_test.go`) keeps
this table and `.env.example` in step with the `Config` struct.
