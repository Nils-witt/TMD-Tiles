import type { SyncRemote } from '../../api/types';
import { SyncRemoteMapsProvider } from './SyncRemoteMapsContext';
import SyncMapsPickerModalContent from './sync-maps-picker-modal/SyncMapsPickerModalContent';

export default function SyncMapsPickerModal({
  remote,
  onClose,
  onSaved,
}: {
  remote: SyncRemote | null;
  onClose: () => void;
  onSaved: () => void;
}) {
  return (
    <SyncRemoteMapsProvider remote={remote}>
      <SyncMapsPickerModalContent remote={remote} onClose={onClose} onSaved={onSaved} />
    </SyncRemoteMapsProvider>
  );
}
