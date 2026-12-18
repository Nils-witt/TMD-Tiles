# Address server

Configured with `ADDRESS_URL` and `ADDRESS_TOKEN` ([Environment variables](../configuration/environment.md)), or found by service discovery, the server talks to one [TMD-Address](https://github.com/Nils-witt/TMD-Address) instance. At runtime, a map's owner or editor turns **Address sync** on in the map's settings; the outcome of the last run is shown on the map.

[`internal/infrastructure/addresssync`](https://github.com/Nils-witt/TMD-Tiles/tree/main/internal/infrastructure/addresssync) connects to one address-serv instance,
configured with `ADDRESS_URL` and a static API token (`ADDRESS_TOKEN`, `tmd_address_api_…`), or found by service discovery. Without it,
`/address-search` and `/address-reverse` answer 503 and `/version` reports `addressServerAvailable: false`, which hides
the related UI.

- `GET /address-search` proxies the address server's address search for the geo object forms, so the token never
  reaches the browser.
- `GET /address-reverse` proxies the address server's reverse lookup (`/api/reverse`), returning the house numbers
  nearest to a position for the geo object form's "Look up address" button.
- Maps with `address_sync_enabled` have the geo objects of their current version pushed by `Syncer`. Each pushed
  object's address-serv `externalId` is `tileserve:<server uuid>:<map uuid>:<object uuid>`, so the syncer can list a
  map's objects by prefix, and several tile server instances can share one address server.
- A run (`ReconcileMap`) matches each object to an address-serv street by name, plus city and district when set. It
  matches the house number too when one exists, then upserts what changed and deletes what is gone. Objects without
  an unambiguous street are skipped. The outcome lands in `address_sync_states` (shown by `GET /maps/{id}`) and is
  announced as a map event with action `address_sync`.
- Runs are driven by hub events for geo objects and maps, debounced so bulk edits cause one run. `ReconcileAll`
  runs at startup, after a hub resync and every `ADDRESS_SYNC_INTERVAL`. It also removes the objects of maps that
  were deleted or switched off, since an event for them may have been missed.
- Only the syncer's own goroutine talks to the address server, so runs never overlap.
