import { useState } from 'react';
import {
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { SyncRemote } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import { useSyncRemotes } from '../../hooks/useSyncRemotes';
import SyncLogModal from '../../features/sync/sync-log-modal/SyncLogModal';
import SyncMapsPickerModal from '../../features/sync/sync-maps-picker-modal/SyncMapsPickerModal';
import SyncRemoteRow from './SyncRemoteRow';
import SyncRemoteEditModal from './SyncRemoteEditModal';
import './SyncRemotesCard.scss';

export default function SyncRemotesCard({ error }: { error: string | null }) {
  const { t } = useTranslation();
  const { remotes, error: loadError, reloadRemotes } = useSyncRemotes();
  const [logRemote, setLogRemote] = useState<SyncRemote | null>(null);
  const [mapsPickerRemote, setMapsPickerRemote] = useState<SyncRemote | null>(null);
  const [editRemote, setEditRemote] = useState<SyncRemote | null>(null);

  return (
    <>
      <Paper className="sync-remotes-card">
        <ErrorBanner message={error ?? loadError} />
        <TableContainer>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>{t('common.name')}</TableCell>
                <TableCell>{t('syncRemote.baseUrlLabel')}</TableCell>
                <TableCell>{t('syncRemote.interval')}</TableCell>
                <TableCell>{t('syncRemote.mapsSynced')}</TableCell>
                <TableCell align="center">{t('syncRemote.enabled')}</TableCell>
                <TableCell align="center">{t('permissions.groups.geoObjects')}</TableCell>
                <TableCell>{t('syncRemote.lastSync')}</TableCell>
                <TableCell>{t('common.actions')}</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {remotes.map((r) => (
                <SyncRemoteRow
                  key={r.id}
                  r={r}
                  onReload={reloadRemotes}
                  onOpenEdit={() => setEditRemote(r)}
                  onOpenLog={() => setLogRemote(r)}
                  onOpenMapsPicker={() => setMapsPickerRemote(r)}
                />
              ))}
            </TableBody>
          </Table>
        </TableContainer>
        {remotes.length === 0 && (
          <Typography variant="body2" color="text.secondary" className="sync-remotes-card__empty">
            {t('syncRemote.emptyRemotes')}
          </Typography>
        )}
        <Typography variant="body2" color="text.secondary" className="sync-remotes-card__note">
          {t('syncRemote.removeNote')}
        </Typography>
      </Paper>

      <SyncRemoteEditModal
        remote={editRemote}
        onClose={() => setEditRemote(null)}
        onSaved={reloadRemotes}
      />
      <SyncLogModal remote={logRemote} onClose={() => setLogRemote(null)} />
      <SyncMapsPickerModal
        remote={mapsPickerRemote}
        onClose={() => setMapsPickerRemote(null)}
        onSaved={reloadRemotes}
      />
    </>
  );
}
