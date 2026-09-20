import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';
import type { MapGroupPermission } from '../../api/types';

export interface MapGroupPermissionsData {
  groupGrants: MapGroupPermission[];
  error: string | null;
  reloadGroupPermissions: () => Promise<void>;
}

const NO_GRANTS: MapGroupPermission[] = [];

export function useMapGroupPermissions(mapUuid: string): MapGroupPermissionsData {
  const api = useApi();
  const {
    data: groupGrants,
    error,
    reload: reloadGroupPermissions,
  } = useApiQuery(
    {
      queryKey: queryKeys.mapGroupPermissions(mapUuid),
      queryFn: () => api.listMapGroupPermissions(mapUuid),
      fresh: true,
    },
    NO_GRANTS,
  );
  return useMemo(
    () => ({ groupGrants, error, reloadGroupPermissions }),
    [groupGrants, error, reloadGroupPermissions],
  );
}
