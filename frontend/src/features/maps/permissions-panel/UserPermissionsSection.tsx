import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useApi } from '../../../hooks/useApi';
import type { MapSummary } from '../../../api/types';
import { useUserDirectory } from '../../../hooks/useUserDirectory';
import { useMapPermissions } from '../../../hooks/useMapPermissions';
import GrantList from './GrantList';
import { pickGrant, type GrantFormState } from './grantForm';

/** The per-user grants on a map. */
export default function UserPermissionsSection({ map }: { map: MapSummary }) {
  const { t } = useTranslation();
  const api = useApi();
  const users = useUserDirectory();
  const { grants, error: loadError, reloadPermissions } = useMapPermissions(map.uuid);
  const [error, setError] = useState<string | null>(null);

  const entries = useMemo(
    () =>
      grants.map((g) => ({ subject: { id: g.username, name: g.username }, grant: pickGrant(g) })),
    [grants],
  );
  const candidates = useMemo(
    () => users.map((u) => ({ id: u.username, name: u.username })),
    [users],
  );

  const save = async (username: string, grant: GrantFormState) => {
    await api.setMapPermission(map.uuid, username, grant);
    await reloadPermissions();
  };

  const revoke = async (username: string) => {
    setError(null);
    try {
      await api.deleteMapPermission(map.uuid, username);
      await reloadPermissions();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <GrantList
      title={t('permissionsPanel.userTitle')}
      subjectLabel={t('permissionsPanel.subjectUser')}
      entries={entries}
      candidates={candidates}
      error={error ?? loadError}
      emptyText={t('permissionsPanel.emptyUsers')}
      onSave={save}
      onRevoke={revoke}
    />
  );
}
