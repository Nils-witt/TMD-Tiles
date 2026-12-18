# Web UI

The web UI is served at `/ui/`. It signs in at the OpenID Connect provider; there is no password of its own. After sign-in it opens the map list.

| Page | Who | What |
|---|---|---|
| **Maps** | everyone | The maps you may see, with filters and a field chooser; open one for its preview |
| Map preview | everyone with access | The tiles of a version, its geo objects and GeoJSON layers, the map details and permissions ([Maps and versions](maps.md)) |
| **API tokens** | everyone | Your long-lived API tokens ([API, tokens and MCP](api.md)) |
| **MCP tokens** | everyone | Your tokens for AI agents |
| **Users**, **Groups** | admins | Permission flags, group members, API keys ([Users, groups and permissions](../runtime/README.md)) |
| **Sync** | admins | Sync remotes ([Sync between instances](../runtime/sync.md)) |
| **Audit** | admins | The audit log |

Changes made elsewhere appear without reloading: the UI listens on `/ws`. What a button offers follows your access to the map; the server checks it again on every request.

When the server has an address server, the geo object forms suggest addresses as you type and can look up the address nearest to a position.
