import type { SyncRemote } from '../../api/types';
import { SyncLogProvider } from './SyncLogContext';
import SyncLogModalContent from './sync-log-modal/SyncLogModalContent';

export default function SyncLogModal({
  remote,
  onClose,
}: {
  remote: SyncRemote | null;
  onClose: () => void;
}) {
  return (
    <SyncLogProvider remote={remote}>
      <SyncLogModalContent remote={remote} onClose={onClose} />
    </SyncLogProvider>
  );
}
