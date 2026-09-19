import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { Group } from '../../api/types';
import { GroupsContext, type GroupsData } from './useGroups';

// GET /groups is open to every authenticated user (so a map owner can pick a
// group when granting a per-map permission), not just admins.
export function GroupsProvider({ children }: { children: ReactNode }) {
  const api = useApi();
  const [groups, setGroups] = useState<Group[]>([]);

  const reloadGroups = useCallback(async () => {
    setGroups(await api.listGroups());
  }, [api]);

  useEffect(() => {
    let cancelled = false;
    api
      .listGroups()
      .then((data) => {
        if (!cancelled) setGroups(data);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [api]);

  const groupsById = useMemo(() => new Map(groups.map((g) => [g.id, g])), [groups]);
  const groupName = useCallback((id: string) => groupsById.get(id)?.name ?? id, [groupsById]);

  const value = useMemo<GroupsData>(
    () => ({ groups, reloadGroups, groupName }),
    [groups, reloadGroups, groupName],
  );

  return <GroupsContext.Provider value={value}>{children}</GroupsContext.Provider>;
}
