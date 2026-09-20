import { useState } from 'react';
import { useApi } from '../../../api/useApi';
import type { MapSummary } from '../../../api/types';
import Modal from '../../../components/Modal';
import ErrorBanner from '../../../components/ErrorBanner';
import UploadProgress from './UploadProgress';
import UploadVersionButton from './UploadVersionButton';
import VersionsTable from './VersionsTable';
import { useMap } from '../../../context/MapContext.tsx';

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
  const api = useApi();
  const { versions, reloadVersions } = useMap();
  const [error, setError] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [progress, setProgress] = useState<{ loaded: number; total: number } | null>(null);

  const handleUpload = async (file: File | undefined) => {
    if (!file || !map) return;
    setError(null);
    setUploading(true);
    setProgress({ loaded: 0, total: 0 });
    const result = await api.uploadMapVersion(map.uuid, file, setProgress);
    setUploading(false);
    setProgress(null);
    if (!result.ok) {
      if (!result.unauthorized)
        setError(result.errorText || `request failed with status ${result.status}`);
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
    if (!confirm(`Delete version ${version}? Its tiles, geo objects and aliases are removed.`))
      return;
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
      title={map ? `Versions — ${map.name}` : 'Versions'}
      onClose={onClose}
      headerExtra={<UploadVersionButton uploading={uploading} onFile={handleUpload} />}
    >
      <ErrorBanner message={error} />
      {progress && <UploadProgress loaded={progress.loaded} total={progress.total} />}
      <VersionsTable
        versions={versions}
        currentVersion={map?.currentVersion ?? ''}
        isAdmin={isAdmin}
        onDownload={download}
        onDelete={remove}
      />
    </Modal>
  );
}
