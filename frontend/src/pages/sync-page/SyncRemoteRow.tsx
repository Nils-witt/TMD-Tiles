import { useEffect, useState } from 'react';
import { Button, Checkbox, Snackbar, Stack, TableCell, TableRow, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import { useApi } from '../../hooks/useApi';
import type { SyncRemote } from '../../api/types';
import { useConfirm } from '../../hooks/useConfirm';
import ErrorBanner from '../../components/ErrorBanner';
import SyncStatus from './SyncStatus';
import './SyncRemoteRow.scss';

// A triggered sync runs in the background (the server answers 202), so the
// row re-reads its remote every few seconds until a new result shows up.
const SYNC_POLL_INTERVAL_MS = 3000;
const SYNC_POLL_TIMEOUT_MS = 60_000;

export default function SyncRemoteRow({
  r,
  onReload,
  onOpenEdit,
  onOpenLog,
  onOpenMapsPicker,
}: {
  r: SyncRemote;
  onReload: () => void;
  onOpenEdit: () => void;
  onOpenLog: () => void;
  onOpenMapsPicker: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const confirm = useConfirm();
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  // Set by "Sync now": the last sync time before it, so a change means the
  // triggered run has reported back.
  const [triggered, setTriggered] = useState<{ since: number; lastSyncAt?: string } | null>(null);
  const syncing = triggered !== null && r.lastSyncAt === triggered.lastSyncAt;

  useEffect(() => {
    if (!syncing) return;
    const timer = setInterval(() => {
      if (Date.now() - triggered.since > SYNC_POLL_TIMEOUT_MS) setTriggered(null);
      else onReload();
    }, SYNC_POLL_INTERVAL_MS);
    return () => clearInterval(timer);
  }, [syncing, triggered, onReload]);

  const updatePatch = async (patch: Partial<SyncRemote>) => {
    setError(null);
    setSaving(true);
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
    setSaving(false);
    onReload();
  };

  const trigger = async () => {
    setError(null);
    try {
      await api.triggerSyncRemote(r.id);
      setNotice(t('syncRemote.syncStarted'));
      setTriggered({ since: Date.now(), lastSyncAt: r.lastSyncAt });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const remove = async () => {
    const ok = await confirm({
      title: t('syncRemote.removeTitle'),
      message: t('syncRemote.removeMessage', { name: r.name }),
      confirmLabel: t('syncRemote.remove'),
      destructive: true,
    });
    if (!ok) return;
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
      <TableCell>
        {r.syncAllMaps ? t('syncRemote.allMaps') : t('syncRemote.selectedMaps')}
      </TableCell>
      <TableCell align="center" padding="checkbox">
        <Checkbox
          checked={r.enabled}
          disabled={saving}
          slotProps={{ input: { 'aria-label': t('syncRemote.enabledAria', { name: r.name }) } }}
          onChange={(e) => updatePatch({ enabled: e.target.checked })}
        />
      </TableCell>
      <TableCell align="center" padding="checkbox">
        <Checkbox
          checked={r.syncGeoObjects}
          disabled={saving}
          slotProps={{
            input: { 'aria-label': t('syncRemote.syncGeoObjectsAria', { name: r.name }) },
          }}
          onChange={(e) => updatePatch({ syncGeoObjects: e.target.checked })}
        />
      </TableCell>
      <TableCell>
        <SyncStatus remote={r} />
        {syncing && (
          <Typography variant="caption" color="text.secondary" role="status">
            {t('syncRemote.syncing')}
          </Typography>
        )}
      </TableCell>
      <TableCell className="sync-remote-row__actions">
        <Stack direction="row" spacing={1} useFlexGap className="sync-remote-row__action-buttons">
          <Button size="small" onClick={onOpenEdit}>
            {t('common.edit')}
          </Button>
          <Button size="small" onClick={onOpenMapsPicker}>
            {t('syncRemote.selectMaps')}
          </Button>
          <Button size="small" onClick={trigger} disabled={syncing}>
            {t('syncRemote.syncNow')}
          </Button>
          <Button size="small" onClick={onOpenLog}>
            {t('syncRemote.logs')}
          </Button>
          <Button size="small" color="error" onClick={remove}>
            {t('common.delete')}
          </Button>
        </Stack>
        <Snackbar
          open={notice !== null}
          autoHideDuration={4000}
          onClose={() => setNotice(null)}
          message={notice}
        />
      </TableCell>
    </TableRow>
  );
}
