import type { MapSummary } from '../../api/types';
import { MapVersionsProvider } from './MapVersionsContext';
import VersionsModalContent from './versions-modal/VersionsModalContent';

export default function VersionsModal({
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
  return (
    <MapVersionsProvider map={map}>
      <VersionsModalContent map={map} isAdmin={isAdmin} onClose={onClose} onUploaded={onUploaded} />
    </MapVersionsProvider>
  );
}
