import { useState } from 'react';
import { useApi } from '../../../hooks/useApi';
import type { MapSummary } from '../../../api/types';
import ErrorBanner from '../../../components/ErrorBanner';
import { useAliases } from '../../../hooks/useAliases';
import AliasesTable from './AliasesTable';
import AddAliasForm from './AddAliasForm';

export default function AliasesPanel({ map }: { map: MapSummary }) {
  const api = useApi();
  const { aliases, error: loadError, reloadAliases } = useAliases(map.uuid);
  const [error, setError] = useState<string | null>(null);
  const [name, setName] = useState('');
  const [version, setVersion] = useState('');

  const save = async () => {
    if (!name.trim() || !version.trim()) return;
    setError(null);
    try {
      await api.setMapAlias(map.uuid, name.trim(), version.trim());
      setName('');
      setVersion('');
      await reloadAliases();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const remove = async (alias: string) => {
    setError(null);
    try {
      await api.deleteMapAlias(map.uuid, alias);
      await reloadAliases();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <ErrorBanner message={error ?? loadError} />
      <AliasesTable aliases={aliases} onRemove={remove} />
      <AddAliasForm
        name={name}
        version={version}
        onNameChange={setName}
        onVersionChange={setVersion}
        onSave={save}
      />
    </>
  );
}
