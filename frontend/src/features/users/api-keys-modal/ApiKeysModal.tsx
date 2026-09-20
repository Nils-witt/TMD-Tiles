import { useState } from 'react';
import { Alert, Stack, Typography } from '@mui/material';
import { useApi } from '../../../hooks/useApi';
import type { ApiKey } from '../../../api/types';
import Modal from '../../../components/Modal';
import CopyButton from '../../../components/CopyButton';
import ErrorBanner from '../../../components/ErrorBanner';
import { useConfirm } from '../../../hooks/useConfirm';
import { useApiKeys } from '../../../hooks/useApiKeys';
import ScopesModal from '../scopes-modal/ScopesModal';
import ApiKeysTable from './ApiKeysTable';
import CreateApiKeyForm from './CreateApiKeyForm';
import PrivateKeyDialog from './PrivateKeyDialog';
import './ApiKeysModalContent.scss';

export default function ApiKeysModal({
  username,
  onClose,
}: {
  username: string | null;
  onClose: () => void;
}) {
  const api = useApi();
  const confirm = useConfirm();
  const { keys, error: loadError, reloadKeys } = useApiKeys(username);
  const [error, setError] = useState<string | null>(null);
  const [name, setName] = useState('');
  const [pubkey, setPubkey] = useState('');
  const [scopesKey, setScopesKey] = useState<ApiKey | null>(null);
  // Held only while the private-key dialog is open; never stored anywhere.
  const [privateKey, setPrivateKey] = useState<string | null>(null);
  const [createdKeyId, setCreatedKeyId] = useState<string | null>(null);

  // Reset the create-key form when a different user's keys are opened.
  const [prevUsername, setPrevUsername] = useState(username);
  if (username !== prevUsername) {
    setPrevUsername(username);
    if (username) {
      setName('');
      setPubkey('');
      setCreatedKeyId(null);
    }
  }

  const generateKeyPair = async () => {
    setError(null);
    try {
      const kp = await api.generateKeyPair();
      // The private key is only ever available here, once; the dialog can't
      // be dismissed until the admin confirms they saved it.
      setPrivateKey(kp.privateKeyPem);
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
      setCreatedKeyId(created.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const revokeKey = async (id: string) => {
    if (!username) return;
    const ok = await confirm({
      title: 'Revoke API key',
      message: 'Revoke this API key? Anything still using it will lose access immediately.',
      confirmLabel: 'Revoke',
      destructive: true,
    });
    if (!ok) return;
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
        {createdKeyId && (
          <Alert severity="success" onClose={() => setCreatedKeyId(null)}>
            <Stack direction="row" spacing={1} className="api-keys-modal-content__created-key">
              <span>
                API key registered. Key ID (use as the JWT "kid" when signing tokens):{' '}
                <code>{createdKeyId}</code>
              </span>
              <CopyButton text={createdKeyId} />
            </Stack>
          </Alert>
        )}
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
      <PrivateKeyDialog privateKeyPem={privateKey} onClose={() => setPrivateKey(null)} />
      <ScopesModal
        username={username}
        apiKey={scopesKey}
        onClose={() => setScopesKey(null)}
        onScopesChanged={reloadKeys}
      />
    </>
  );
}
