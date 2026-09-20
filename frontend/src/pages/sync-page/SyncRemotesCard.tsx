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
import type { SyncRemote } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import { useSyncRemotes } from '../../hooks/useSyncRemotes';
import SyncLogModal from '../../features/sync/sync-log-modal/SyncLogModal';
import SyncMapsPickerModal from '../../features/sync/sync-maps-picker-modal/SyncMapsPickerModal';
import SyncRemoteRow from './SyncRemoteRow';
import SyncRemoteEditModal from './SyncRemoteEditModal';
import './SyncRemotesCard.scss';

export default function SyncRemotesCard({ error }: { error: string | null }) {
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
                <TableCell>Name</TableCell>
                <TableCell>Base URL</TableCell>
                <TableCell>Interval</TableCell>
                <TableCell>Maps synced</TableCell>
                <TableCell align="center">Enabled</TableCell>
                <TableCell align="center">Geo objects</TableCell>
                <TableCell>Last sync</TableCell>
                <TableCell>Actions</TableCell>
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
            No sync remotes configured yet.
          </Typography>
        )}
        <Typography variant="body2" color="text.secondary" className="sync-remotes-card__note">
          Removing a remote stops future syncing; maps already mirrored from it keep their local
          data. Deletions on the remote are never propagated here.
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
