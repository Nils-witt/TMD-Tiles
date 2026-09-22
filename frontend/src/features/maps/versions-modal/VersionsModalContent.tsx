import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useApi } from '../../../hooks/useApi';
import type { MapSummary } from '../../../api/types';
import Modal from '../../../components/Modal';
import ErrorBanner from '../../../components/ErrorBanner';
import { useConfirm } from '../../../hooks/useConfirm';
import UploadProgress from './UploadProgress';
import UploadVersionButton from './UploadVersionButton';
import VersionsTable from './VersionsTable';
import { useMap } from '../../../hooks/useMap.ts';
import SyncedMapNotice from '../SyncedMapNotice';
import { isSyncedMap } from '../syncedMap';

export default function VersionsModalContent({
  map,
  isAdmin,
  onClose,
  onUploaded,
}: {
  map: MapSummary | null;
  isAdmin: boolean;
  onClose: () => void;
  onUploaded: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const confirm = useConfirm();
  const { versions, reloadVersions } = useMap();
  const [error, setError] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [progress, setProgress] = useState<{ loaded: number; total: number } | null>(null);
  const uploadAbortRef = useRef<AbortController | null>(null);
  // A synced map's versions come from its remote: uploading one or deleting
  // one is refused, since the next sync would undo it.
  const synced = isSyncedMap(map);

  const handleUpload = async (file: File | undefined) => {
    if (!file || !map) return;
    setError(null);
    setUploading(true);
    setProgress({ loaded: 0, total: 0 });
    const abort = new AbortController();
    uploadAbortRef.current = abort;
    const result = await api.uploadMapVersion(map.uuid, file, setProgress, abort.signal);
    uploadAbortRef.current = null;
    setUploading(false);
    setProgress(null);
    if (result.cancelled) return;
    if (!result.ok) {
      if (!result.unauthorized)
        setError(result.errorText || t('versionsModal.uploadFailed', { status: result.status }));
    } else {
      reloadVersions();
      onUploaded();
    }
  };

  const download = async (version: string) => {
    if (!map) return;
    try {
      const blob = await api.downloadMapVersion(map.uuid, version);
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `${map.uuid}-v${version}.zip`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const remove = async (version: string) => {
    if (!map) return;
    const ok = await confirm({
      title: t('versionsModal.deleteTitle'),
      message: t('versionsModal.deleteMessage', { version }),
      confirmLabel: t('common.delete'),
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await api.deleteMapVersion(map.uuid, version);
      reloadVersions();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <Modal
      open={!!map}
      title={map ? t('versionsModal.title', { name: map.name }) : t('versionsModal.titleDefault')}
      onClose={onClose}
      headerExtra={
        <UploadVersionButton uploading={uploading} disabled={synced} onFile={handleUpload} />
      }
    >
      {map && <SyncedMapNotice map={map} />}
      <ErrorBanner message={error} />
      {progress && (
        <UploadProgress
          loaded={progress.loaded}
          total={progress.total}
          onCancel={() => uploadAbortRef.current?.abort()}
        />
      )}
      <VersionsTable
        versions={versions}
        currentVersion={map?.currentVersion ?? ''}
        isAdmin={isAdmin}
        canDelete={!synced}
        onDownload={download}
        onDelete={remove}
      />
    </Modal>
  );
}
