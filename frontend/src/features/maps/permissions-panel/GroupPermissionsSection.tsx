import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useApi } from '../../../hooks/useApi';
import type { MapSummary } from '../../../api/types';
import { useGroupDirectory } from '../../../hooks/useGroupDirectory';
import { useMapGroupPermissions } from '../../../hooks/useMapGroupPermissions';
import GrantList from './GrantList';
import { pickGrant, type GrantFormState } from './grantForm';

/** The per-group grants on a map. */
export default function GroupPermissionsSection({ map }: { map: MapSummary }) {
  const { t } = useTranslation();
  const api = useApi();
  const { groups, groupName } = useGroupDirectory();
  const {
    groupGrants,
    error: loadError,
    reloadGroupPermissions,
  } = useMapGroupPermissions(map.uuid);
  const [error, setError] = useState<string | null>(null);

  const entries = useMemo(
    () =>
      groupGrants.map((g) => ({
        subject: { id: g.groupId, name: groupName(g.groupId) },
        grant: pickGrant(g),
      })),
    [groupGrants, groupName],
  );
  const candidates = useMemo(() => groups.map((g) => ({ id: g.id, name: g.name })), [groups]);

  const save = async (groupId: string, grant: GrantFormState) => {
    await api.setMapGroupPermission(map.uuid, groupId, grant);
    await reloadGroupPermissions();
  };

  const revoke = async (groupId: string) => {
    setError(null);
    try {
      await api.deleteMapGroupPermission(map.uuid, groupId);
      await reloadGroupPermissions();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <GrantList
      title={t('permissionsPanel.groupTitle')}
      subjectLabel={t('permissionsPanel.subjectGroup')}
      entries={entries}
      candidates={candidates}
      error={error ?? loadError}
      emptyText={t('permissionsPanel.emptyGroups')}
      onSave={save}
      onRevoke={revoke}
    />
  );
}
