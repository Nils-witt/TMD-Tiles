import { Alert } from '@mui/material';
import { useTranslation } from 'react-i18next';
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
  const { t } = useTranslation();
  if (!isSyncedMap(map)) return null;
  return (
    <Alert severity="info" className={className}>
      {t('syncedMapNotice.message', { source: syncSourceLabel(map) })}
    </Alert>
  );
}
