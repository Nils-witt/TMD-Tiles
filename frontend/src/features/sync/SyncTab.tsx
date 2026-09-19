import { ServerPublicKeyProvider } from './ServerPublicKeyContext';
import { SyncRemotesProvider } from './SyncRemotesContext';
import SyncTabContent from './sync-tab/SyncTabContent';

export default function SyncTab() {
  return (
    <ServerPublicKeyProvider>
      <SyncRemotesProvider>
        <SyncTabContent />
      </SyncRemotesProvider>
    </ServerPublicKeyProvider>
  );
}
