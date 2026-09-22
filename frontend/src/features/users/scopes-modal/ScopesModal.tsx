import { useState } from 'react';
import { Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import { useApi } from '../../../hooks/useApi';
import type { ApiKey } from '../../../api/types';
import Modal from '../../../components/Modal';
import ErrorBanner from '../../../components/ErrorBanner';
import { useConfirm } from '../../../hooks/useConfirm';
import { useMaps } from '../../../hooks/useMaps';
import { useApiKeyScopes } from '../../../hooks/useApiKeyScopes';
import ScopesTable from './ScopesTable';
import AddScopeForm from './AddScopeForm';
import './ScopesModalContent.scss';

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
  const { t } = useTranslation();
  const api = useApi();
  const confirm = useConfirm();
  const { maps, mapName } = useMaps();
  const { scopes, error: loadError, reloadScopes } = useApiKeyScopes(username, apiKey?.id ?? null);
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
    if (!username || !apiKey) return;
    const ok = await confirm({
      title: t('scopesModal.removeTitle'),
      message: t('scopesModal.removeMessage'),
      confirmLabel: t('syncRemote.remove'),
      destructive: true,
    });
    if (!ok) return;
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
    if (!username || !apiKey) return;
    const ok = await confirm({
      title: t('scopesModal.clearAllTitle'),
      message: t('scopesModal.clearAllMessage'),
      confirmLabel: t('scopesModal.clearAll'),
      destructive: true,
    });
    if (!ok) return;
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
      title={
        apiKey
          ? t('scopesModal.title', { name: apiKey.name || apiKey.id })
          : t('scopesModal.titleDefault')
      }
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
        {t('scopesModal.note')}
      </Typography>
    </Modal>
  );
}
