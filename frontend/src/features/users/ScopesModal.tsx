import type { ApiKey } from '../../api/types';
import { ApiKeyScopesProvider } from './ApiKeyScopesContext';
import ScopesModalContent from './scopes-modal/ScopesModalContent';

export default function ScopesModal({
  username,
  apiKey,
  onClose,
  onScopesChanged,
}: {
  username: string | null;
  apiKey: ApiKey | null;
  onClose: () => void;
  onScopesChanged: () => void;
}) {
  return (
    <ApiKeyScopesProvider username={username} apiKey={apiKey}>
      <ScopesModalContent
        username={username}
        apiKey={apiKey}
        onClose={onClose}
        onScopesChanged={onScopesChanged}
      />
    </ApiKeyScopesProvider>
  );
}
