import { useMemo } from 'react';
import { useApi } from './useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from './useApiQuery';
import type { DirectoryGroup } from '../api/types';

export interface GroupDirectoryData {
  groups: DirectoryGroup[];
  groupName: (id: string) => string;
}

const NO_GROUPS: DirectoryGroup[] = [];

/** Every group's id and name, for admins and map owners to pick whom to
 * share a map with. The full GET /groups list, with what each grants, is
 * admin-only. */
export function useGroupDirectory(): GroupDirectoryData {
  const api = useApi();
  const { data: groups } = useApiQuery(
    { queryKey: queryKeys.groupDirectory, queryFn: () => api.listGroupDirectory() },
    NO_GROUPS,
  );

  const groupName = useMemo(() => {
    const byId = new Map(groups.map((g) => [g.id, g]));
    return (id: string) => byId.get(id)?.name ?? id;
  }, [groups]);

  return useMemo(() => ({ groups, groupName }), [groups, groupName]);
}
