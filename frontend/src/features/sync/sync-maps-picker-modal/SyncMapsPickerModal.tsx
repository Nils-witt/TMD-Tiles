import { useState } from 'react';
import { Button } from '@mui/material';
import { useTranslation } from 'react-i18next';
import { useApi } from '../../../hooks/useApi';
import type { SyncRemote } from '../../../api/types';
import Modal from '../../../components/Modal';
import ErrorBanner from '../../../components/ErrorBanner';
import { useSyncRemoteMaps } from '../../../hooks/useSyncRemoteMaps';
import SyncModeOptions from './SyncModeOptions';
import RemoteMapsTable from './RemoteMapsTable';

export default function SyncMapsPickerModal({
  remote,
  onClose,
  onSaved,
}: {
  remote: SyncRemote | null;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const { remoteMaps, selectedMapUuids, error: loadError } = useSyncRemoteMaps(remote?.id ?? null);
  const [selected, setSelected] = useState<Set<string>>(() => new Set(selectedMapUuids));
  const [syncAll, setSyncAll] = useState(remote?.syncAllMaps ?? false);
  const [syncNew, setSyncNew] = useState(remote?.syncNewMaps ?? false);
  const [error, setError] = useState<string | null>(null);

  // Re-seed the form when a different remote is opened or its saved
  // selection is (re)loaded.
  const [prevRemote, setPrevRemote] = useState(remote);
  if (remote !== prevRemote) {
    setPrevRemote(remote);
    if (remote) {
      setSyncAll(remote.syncAllMaps);
      setSyncNew(remote.syncNewMaps);
      setError(null);
    }
  }
  const [prevSelectedMapUuids, setPrevSelectedMapUuids] = useState(selectedMapUuids);
  if (selectedMapUuids !== prevSelectedMapUuids) {
    setPrevSelectedMapUuids(selectedMapUuids);
    setSelected(new Set(selectedMapUuids));
  }

  const toggle = (uuid: string, checked: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (checked) next.add(uuid);
      else next.delete(uuid);
      return next;
    });
  };

  const save = async () => {
    if (!remote) return;
    setError(null);
    try {
      await api.updateSyncRemote(remote.id, {
        name: remote.name,
        baseUrl: remote.baseUrl,
        remoteApiKeyId: remote.remoteApiKeyId,
        pollIntervalSec: remote.pollIntervalSec,
        enabled: remote.enabled,
        syncAllMaps: syncAll,
        syncNewMaps: syncNew,
        syncGeoObjects: remote.syncGeoObjects,
        selectedMapUuids: Array.from(selected),
      });
      onSaved();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <Modal
      open={!!remote}
      title={
        remote
          ? t('syncMapsPickerModal.title', { name: remote.name })
          : t('syncMapsPickerModal.titleDefault')
      }
      onClose={onClose}
      headerExtra={
        <Button size="small" variant="contained" onClick={save}>
          {t('common.save')}
        </Button>
      }
    >
      <ErrorBanner message={error ?? loadError} />
      <SyncModeOptions
        syncAll={syncAll}
        syncNew={syncNew}
        onSyncAllChange={setSyncAll}
        onSyncNewChange={setSyncNew}
      />
      <RemoteMapsTable remoteMaps={remoteMaps} selected={selected} onToggle={toggle} />
    </Modal>
  );
}
