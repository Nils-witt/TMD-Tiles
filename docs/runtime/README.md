# Users, groups and permissions

Admins manage access in the web UI on the **Users** and **Groups** pages and on each map's permissions. Accounts are created the first time their access token is used, with no permissions; members of `ADMIN_GROUP` are admins. The model lives in `internal/usecase/access` ([Architecture](../development/architecture.md#authorization)).

## Global permission flags

Set per user and per group; a user holds the flags of their groups too. An admin holds every flag.

| Flag | Allows |
|---|---|
| `canCreate` | Creating maps |
| `canEdit` | Editing every map: settings, versions, aliases, layers |
| `canDelete` | Deleting maps and versions |
| `canEditGeoObjects` | Editing geo objects and their groups |
| `canDeleteGeoObjects` | Deleting geo objects |
| `canViewAll` | Seeing every map |
| `canViewAllVersions` | Seeing every version, not only the current one |
| `isAdmin` | Everything, plus users, groups, API keys, sync remotes and the audit log |

## Map grants

Per-user and per-group grants on one map only add to the global flags, never take away. Every grant implies view. `canView` covers only the current version; the edit, delete and `canViewAllVersions` grants extend it to all versions. The geo object grants don't extend to the map itself, its versions or aliases. A map's owner (shown on the map, transferable) and admins may manage its grants.

## Map settings

| Setting | Effect |
|---|---|
| Visible to all | Every signed-in user sees the map |
| Anonymous allowed | Its tiles are served without a token, unless `ANONYMOUS_DISABLED` is set; `ANONYMOUS_ALLOWED_SUBNETS` limits it to client subnets (see `TRUSTED_PROXIES`) |
| Current version | The version `current` resolves to; viewers without all-versions access see only this one |
| Aliases | Named versions such as `stable`, usable wherever a version number is |
| Address sync | Pushes the current version's geo objects to the address server ([Address server](address-server.md)) |

## API keys

Admins register RS256 public keys for a user (**Users** → API keys). A client signs short-lived JWTs with the private key, which the server never holds. A key's scopes can limit it to certain maps and versions. Sync remotes authenticate with this kind of key ([Sync between instances](sync.md)).

Like API and MCP tokens, API keys never reach admin-only routes or token management.
