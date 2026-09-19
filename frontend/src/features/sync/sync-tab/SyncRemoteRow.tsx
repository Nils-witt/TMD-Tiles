import { useState } from 'react';
import { Button, Checkbox, Stack, TableCell, TableRow } from '@mui/material';
import { useApi } from '../../../api/useApi';
import type { SyncRemote } from '../../../api/types';
import ErrorBanner from '../../../components/ErrorBanner';
import SyncStatus from './SyncStatus';
import './SyncRemoteRow.scss';

export default function SyncRemoteRow({
  r,
  onReload,
  onOpenLog,
  onOpenMapsPicker,
}: {
  r: SyncRemote;
  onReload: () => void;
  onOpenLog: () => void;
  onOpenMapsPicker: () => void;
}) {
  const api = useApi();
  const [error, setError] = useState<string | null>(null);

  const updatePatch = async (patch: Partial<SyncRemote>) => {
    setError(null);
    try {
      await api.updateSyncRemote(r.id, {
        name: r.name,
        baseUrl: r.baseUrl,
        remoteApiKeyId: r.remoteApiKeyId,
        pollIntervalSec: r.pollIntervalSec,
        enabled: r.enabled,
        syncAllMaps: r.syncAllMaps,
        syncNewMaps: r.syncNewMaps,
        syncGeoObjects: r.syncGeoObjects,
        ...patch,
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
    onReload();
  };

  const edit = async () => {
    const name = prompt('Name', r.name);
    if (name === null) return;
    const baseUrl = prompt('Base URL', r.baseUrl);
    if (baseUrl === null) return;
    const remoteApiKeyId = prompt('Remote API key ID', r.remoteApiKeyId);
    if (remoteApiKeyId === null) return;
    const pollIntervalSecStr = prompt('Poll interval (seconds)', String(r.pollIntervalSec));
    if (pollIntervalSecStr === null) return;
    setError(null);
    try {
      await api.updateSyncRemote(r.id, {
        name,
        baseUrl,
        remoteApiKeyId,
        pollIntervalSec: parseInt(pollIntervalSecStr, 10),
        enabled: r.enabled,
        syncAllMaps: r.syncAllMaps,
        syncNewMaps: r.syncNewMaps,
        syncGeoObjects: r.syncGeoObjects,
      });
      onReload();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const trigger = async () => {
    setError(null);
    try {
      await api.triggerSyncRemote(r.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const remove = async () => {
    if (!confirm('Remove this sync remote? Already-mirrored maps keep their local data.')) return;
    setError(null);
    try {
      await api.deleteSyncRemote(r.id);
      onReload();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <TableRow>
      <TableCell>
        {r.name}
        <ErrorBanner message={error} />
      </TableCell>
      <TableCell>{r.baseUrl}</TableCell>
      <TableCell>{r.pollIntervalSec}s</TableCell>
      <TableCell>{r.syncAllMaps ? 'All maps' : 'Selected maps'}</TableCell>
      <TableCell align="center" padding="checkbox">
        <Checkbox
          checked={r.enabled}
          onChange={(e) => updatePatch({ enabled: e.target.checked })}
        />
      </TableCell>
      <TableCell align="center" padding="checkbox">
        <Checkbox
          checked={r.syncGeoObjects}
          onChange={(e) => updatePatch({ syncGeoObjects: e.target.checked })}
        />
      </TableCell>
      <TableCell>
        <SyncStatus remote={r} />
      </TableCell>
      <TableCell className="sync-remote-row__actions">
        <Stack direction="row" spacing={1} useFlexGap className="sync-remote-row__action-buttons">
          <Button size="small" onClick={edit}>
            Edit
          </Button>
          <Button size="small" onClick={onOpenMapsPicker}>
            Select maps
          </Button>
          <Button size="small" onClick={trigger}>
            Sync now
          </Button>
          <Button size="small" onClick={onOpenLog}>
            Logs
          </Button>
          <Button size="small" color="error" onClick={remove}>
            Delete
          </Button>
        </Stack>
      </TableCell>
    </TableRow>
  );
}
