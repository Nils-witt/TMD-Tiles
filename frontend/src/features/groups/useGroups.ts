import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';
import type { Group } from '../../api/types';

export interface GroupsData {
  groups: Group[];
  reloadGroups: () => Promise<void>;
  groupName: (id: string) => string;
}

const NO_GROUPS: Group[] = [];

// GET /groups is open to every authenticated user (so a map owner can pick a
// group when granting a per-map permission), not just admins.
export function useGroups(): GroupsData {
  const api = useApi();
  const { data: groups, reload: reloadGroups } = useApiQuery(
    { queryKey: queryKeys.groups, queryFn: () => api.listGroups() },
    NO_GROUPS,
  );

  const groupName = useMemo(() => {
    const byId = new Map(groups.map((g) => [g.id, g]));
    return (id: string) => byId.get(id)?.name ?? id;
  }, [groups]);

  return useMemo(() => ({ groups, reloadGroups, groupName }), [groups, reloadGroups, groupName]);
}
