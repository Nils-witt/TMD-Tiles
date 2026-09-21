import type { MapSummary } from '../../api/types.ts';

/** Whether the map is mirrored from a sync remote. Such a map is read-only
 * except for its permissions and owner: the next sync would overwrite any
 * other change, so the server refuses them. */
export function isSyncedMap(map: MapSummary | null | undefined): boolean {
  return !!map?.syncRemoteId;
}

/** Where a synced map comes from, e.g. "upstream-a". */
export function syncSourceLabel(map: MapSummary): string {
  return map.syncRemoteName || map.syncRemoteId || 'a sync remote';
}
