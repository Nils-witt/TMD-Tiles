import { useState } from 'react';
import { Typography } from '@mui/material';
import { useApi } from '../../../api/useApi';
import type { ApiKey } from '../../../api/types';
import Modal from '../../../components/Modal';
import ErrorBanner from '../../../components/ErrorBanner';
import { useApiKeys } from '../useApiKeys';
import ScopesModal from '../ScopesModal';
import ApiKeysTable from './ApiKeysTable';
import CreateApiKeyForm from './CreateApiKeyForm';
import './ApiKeysModalContent.scss';

export default function ApiKeysModalContent({
  username,
  onClose,
}: {
  username: string | null;
  onClose: () => void;
}) {
  const api = useApi();
  const { keys, error: loadError, reloadKeys } = useApiKeys();
  const [error, setError] = useState<string | null>(null);
  const [name, setName] = useState('');
  const [pubkey, setPubkey] = useState('');
  const [scopesKey, setScopesKey] = useState<ApiKey | null>(null);

  // Reset the create-key form when a different user's keys are opened.
  const [prevUsername, setPrevUsername] = useState(username);
  if (username !== prevUsername) {
    setPrevUsername(username);
    if (username) {
      setName('');
      setPubkey('');
    }
  }

  const generateKeyPair = async () => {
    setError(null);
    try {
      const kp = await api.generateKeyPair();
      // The private key is only ever available here, once — a blocking
      // prompt (pre-filled, selectable) is the simplest way to give the
      // admin a chance to copy it before it's gone for good.
      prompt('Save this private key now — it will not be shown again:', kp.privateKeyPem);
      setPubkey(kp.publicKeyPem);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const createKey = async () => {
    if (!username || !name.trim() || !pubkey.trim()) return;
    setError(null);
    try {
      const created = await api.createApiKey(username, {
        name: name.trim(),
        publicKeyPem: pubkey.trim(),
      });
      setName('');
      setPubkey('');
      await reloadKeys();
      // Nothing secret comes back here — the server never sees a private
      // key — but the caller still needs to know which id to use as the
      // JWT `kid` when signing tokens for this key.
      alert('API key registered. Key ID (use as the JWT "kid" when signing tokens): ' + created.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const revokeKey = async (id: string) => {
    if (!username) return;
    if (!confirm('Revoke this API key? Anything still using it will lose access immediately.'))
      return;
    setError(null);
    try {
      await api.deleteApiKey(username, id);
      await reloadKeys();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <Modal
        open={!!username}
        title={username ? `API keys — ${username}` : 'API keys'}
        onClose={onClose}
      >
        <ErrorBanner message={error ?? loadError} />
        <ApiKeysTable keys={keys} onOpenScopes={setScopesKey} onRevoke={revokeKey} />
        <CreateApiKeyForm
          name={name}
          pubkey={pubkey}
          onNameChange={setName}
          onPubkeyChange={setPubkey}
          onGenerate={generateKeyPair}
          onCreate={createKey}
        />
        <Typography variant="body2" color="text.secondary" className="api-keys-modal-content__note">
          The key authenticates as this user (their full permissions apply, narrowed by "Scopes"
          below if any are set). The caller generates its own RSA key pair and signs short-lived
          JWTs with the private half — this server only ever stores the public half. Click "Generate
          key pair" to have this server generate one for you (the private key is shown exactly once,
          copy it immediately), or paste a public key generated elsewhere. Use the resulting key's
          ID as the "Remote API key ID" when registering this server as a sync remote on another
          instance.
        </Typography>
      </Modal>
      <ScopesModal
        username={username}
        apiKey={scopesKey}
        onClose={() => setScopesKey(null)}
        onScopesChanged={reloadKeys}
      />
    </>
  );
}
