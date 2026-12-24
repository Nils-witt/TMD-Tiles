# Security Policy

## Supported versions

Fixes go into the latest release only. Upgrade to it before reporting, if you can.

| Version | Supported |
| --- | --- |
| Latest `v8.x` release | Yes |
| Older releases | No |
| `main` | Best effort (not a release) |

## Reporting a vulnerability

Report it privately. Don't open a public issue, pull request or discussion.

1. Open the repository's [Security tab](https://github.com/Nils-witt/TMD-Tiles/security) and choose **Report a vulnerability**. This is [GitHub's private vulnerability reporting](https://github.com/Nils-witt/TMD-Tiles/security/advisories/new).
2. Describe:
   - the affected version or commit
   - how it is deployed (behind which reverse proxy, with which authentication: OIDC, read-only issuers, client certificates via `PROXY_AUTH_HEADER`, API keys or API tokens, anonymous tiles)
   - the steps to reproduce it
   - what an attacker gains
3. A proof of concept helps. Test only against your own deployment, never against someone else's instance or data.

You can expect:

- An acknowledgement within 7 days.
- An assessment, and either a fix plan or the reason it is not treated as a vulnerability.
- Updates in the advisory until it is resolved.
- A fix released as a new version, then the advisory published. You are credited in it unless you ask not to be.

Please keep the report confidential until the advisory is published.

## Scope

In scope is this repository: the tile server (`cmd/tiles`) with its embedded web UI, the Docker image `ghcr.io/nils-witt/tmd-tiles` and the release binaries. That includes, for example:

- authentication and authorization: OIDC tokens, read-only issuers and mTLS clients writing, RS256 API keys and their map and version limits, API tokens (also as `?token=`), service accounts
- access to private maps, hidden versions, geo objects or layers without the permission, and anonymous tile access beyond its subnets
- uploads: path traversal ("zip slip"), archive bombs, files outside the tile pyramid
- sync between instances: a remote server that can write beyond the mirrored maps
- cross-site scripting in the web UI, and data leaking through errors or logs

Out of scope:

- Issues that need a misconfigured deployment, such as anonymous tiles allowed from every network, forwarded headers trusted from any peer, or a reverse proxy that passes the client's own `PROXY_AUTH_HEADER` through. See [the reverse proxy docs](docs/external/reverse-proxy.md) for the required setup.
- Vulnerabilities in dependencies without a way to reach them through the server. Dependabot and `govulncheck` cover those.
- Denial of service by volume. Rate limiting is the reverse proxy's job.
- The rest of the TMD stack: the other TMD services, which have their own repositories: the API (TMD-API), the SPA (TMD-SPA), tmd-kit (TMD-Kit), address-serv (TMD-Address), address-collectors and the units server (TMD-Units). Report to the repository concerned. If you are unsure which one, report here.
