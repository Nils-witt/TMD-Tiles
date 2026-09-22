import { Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { SyncRemote } from '../../api/types';
import { fmtDate } from '../../lib/format';

export default function SyncStatus({ remote: r }: { remote: SyncRemote }) {
  const { t } = useTranslation();
  if (!r.lastSyncAt)
    return (
      <Typography variant="body2" color="text.secondary">
        {t('syncRemote.neverSynced')}
      </Typography>
    );
  const status =
    r.lastSyncStatus === 'error' ? (
      <Typography component="span" color="error.main">
        {t('syncRemote.error')}
      </Typography>
    ) : (
      r.lastSyncStatus || '-'
    );
  return (
    <>
      {status}
      <br />
      <Typography variant="caption" color="text.secondary">
        {fmtDate(r.lastSyncAt)}
      </Typography>
      {r.lastSyncError && (
        <>
          <br />
          <Typography variant="caption" color="text.secondary" title={r.lastSyncError}>
            {r.lastSyncError.length > 60 ? r.lastSyncError.slice(0, 60) + '…' : r.lastSyncError}
          </Typography>
        </>
      )}
    </>
  );
}
