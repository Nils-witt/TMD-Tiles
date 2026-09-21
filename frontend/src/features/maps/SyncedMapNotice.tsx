import { Alert } from '@mui/material';
import type { MapSummary } from '../../api/types.ts';
import { isSyncedMap, syncSourceLabel } from './syncedMap.ts';

/** Explains why a synced map can't be edited; renders nothing for other maps. */
export default function SyncedMapNotice({
  map,
  className,
}: {
  map: MapSummary;
  className?: string;
}) {
  if (!isSyncedMap(map)) return null;
  return (
    <Alert severity="info" className={className}>
      Synced from {syncSourceLabel(map)}, so it is read-only here. Only its permissions and owner
      can be changed.
    </Alert>
  );
}
