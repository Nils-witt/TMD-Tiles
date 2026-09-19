import { ApiKeysProvider } from './ApiKeysContext';
import ApiKeysModalContent from './api-keys-modal/ApiKeysModalContent';

export default function ApiKeysModal({
  username,
  onClose,
}: {
  username: string | null;
  onClose: () => void;
}) {
  return (
    <ApiKeysProvider username={username}>
      <ApiKeysModalContent username={username} onClose={onClose} />
    </ApiKeysProvider>
  );
}
