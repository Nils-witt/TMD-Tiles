import { useState } from 'react';
import { Typography } from '@mui/material';
import { useApi } from '../../../api/useApi';
import type { ApiKey } from '../../../api/types';
import Modal from '../../../components/Modal';
import ErrorBanner from '../../../components/ErrorBanner';
import { useMaps } from '../../maps/useMaps';
import { useApiKeyScopes } from '../useApiKeyScopes';
import ScopesTable from './ScopesTable';
import AddScopeForm from './AddScopeForm';
import './ScopesModalContent.scss';

export default function ScopesModalContent({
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
  const api = useApi();
  const { maps, mapName } = useMaps();
  const { scopes, error: loadError, reloadScopes } = useApiKeyScopes();
  const [error, setError] = useState<string | null>(null);
  const [addMap, setAddMap] = useState('');
  const [addVersions, setAddVersions] = useState('');

  // Reset the add-scope form when a different key is opened.
  const [prevApiKey, setPrevApiKey] = useState(apiKey);
  if (apiKey !== prevApiKey) {
    setPrevApiKey(apiKey);
    if (apiKey) {
      setAddMap('');
      setAddVersions('');
    }
  }

  const addScope = async () => {
    if (!username || !apiKey || !addMap) return;
    setError(null);
    try {
      const versions = addVersions.trim()
        ? addVersions
            .split(',')
            .map((v) => v.trim())
            .filter(Boolean)
        : null;
      await api.setApiKeyScope(username, apiKey.id, addMap, versions);
      setAddVersions('');
      await reloadScopes();
      onScopesChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const removeScope = async (mapId: string) => {
    if (
      !confirm(
        "Remove this map from the key's scope? If it's the last entry, the key will be locked out of every map until you add another entry or clear its scope entirely.",
      )
    )
      return;
    if (!username || !apiKey) return;
    setError(null);
    try {
      await api.deleteApiKeyScope(username, apiKey.id, mapId);
      await reloadScopes();
      onScopesChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const clearScope = async () => {
    if (
      !confirm(
        'Clear all scope restrictions? This key will regain unrestricted access (same as its user).',
      )
    )
      return;
    if (!username || !apiKey) return;
    setError(null);
    try {
      await api.deleteAllApiKeyScopes(username, apiKey.id);
      await reloadScopes();
      onScopesChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <Modal
      open={!!apiKey}
      title={apiKey ? `Scopes — ${apiKey.name || apiKey.id}` : 'Scopes'}
      onClose={onClose}
    >
      <ErrorBanner message={error ?? loadError} />
      <ScopesTable scopes={scopes} mapName={mapName} onRemove={removeScope} />
      <AddScopeForm
        maps={maps}
        addMap={addMap}
        addVersions={addVersions}
        onAddMapChange={setAddMap}
        onAddVersionsChange={setAddVersions}
        onAdd={addScope}
        onClear={clearScope}
      />
      <Typography variant="body2" color="text.secondary" className="scopes-modal-content__note">
        Once this key has any scope entry, it can only access the maps listed here — and, where a
        version list is given, only those versions of that map — regardless of what its user could
        otherwise do. Removing entries one at a time only ever narrows access further; a key with an
        entry removed down to zero remains locked out. Use "Clear all" to explicitly restore
        unrestricted access.
      </Typography>
    </Modal>
  );
}
