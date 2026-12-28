# Maps and versions

## Maps

Creating a map takes the `canCreate` flag. A new map is private: only its owner and admins see it until it is made **Visible to all** or someone is granted access ([Users, groups and permissions](../runtime/README.md)). A map can be copied with all its content.

## Versions

Every upload of a zip of `z/x/y.png` tiles becomes a new numbered version. The server indexes it, computes its bounds and builds a downloadable archive. **Manage versions** in the map preview lists the versions and uploads new ones; the map's details set its current version.

A version can be addressed by:

- its number;
- `current`, the map's current version;
- an alias such as `stable` (`PUT /maps/{id}/aliases/{alias}`).

Tiles are served at `/maps/{id}/version/{version}/{z}/{x}/{y}.png`. Map clients pass an API token in the `Authorization` header or as `?token=`; maps with anonymous access need none.

## Uploading

- `POST /maps/{id}/upload` takes the whole zip in one request. An archive may be up to `MAX_UPLOAD_BYTES` (default 5 GiB), however it is sent.
- The resumable upload (`POST /maps/{id}/uploads`, then `PATCH` chunks of at most 32 MiB, then `…/complete`) suits large archives and unreliable connections; the tile generator uses it. The version goes live only once the whole archive has arrived, and an upload not completed within 24 hours is deleted.

## Geo objects and layers

Each version holds geo objects (named points with an address, in colourable groups) and any number of GeoJSON layers. Editing geo objects takes `canEditGeoObjects` or a matching map grant; uploading layers takes edit access to the map.

Mirrored maps ([Sync between instances](../runtime/sync.md)) are read-only.
