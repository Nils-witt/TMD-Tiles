import type { MapAccess, MapSummary } from '../../api/types.ts';
import { isSyncedMap } from './syncedMap.ts';

const NO_ACCESS: MapAccess = {
  canEdit: false,
  canDelete: false,
  canUploadVersion: false,
  canEditGeoObjects: false,
  canDeleteGeoObjects: false,
  canManage: false,
};

/** What the UI may offer on `map`: the caller's rights as the server reports
 * them, without everything a synced map refuses whoever asks (all but its
 * permissions and owner). A map without `access` offers nothing, so a button
 * never stays enabled for an action the server would refuse. */
export function mapAccess(map: MapSummary | null | undefined): MapAccess {
  const access = map?.access ?? NO_ACCESS;
  return isSyncedMap(map) ? { ...NO_ACCESS, canManage: access.canManage } : access;
}
