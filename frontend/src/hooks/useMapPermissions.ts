import { useMemo } from 'react';
import { useApi } from './useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from './useApiQuery';
import type { MapPermission } from '../api/types';

export interface MapPermissionsData {
  grants: MapPermission[];
  error: string | null;
  reloadPermissions: () => Promise<void>;
}

const NO_GRANTS: MapPermission[] = [];

export function useMapPermissions(mapUuid: string): MapPermissionsData {
  const api = useApi();
  const {
    data: grants,
    error,
    reload: reloadPermissions,
  } = useApiQuery(
    {
      queryKey: queryKeys.mapPermissions(mapUuid),
      queryFn: () => api.listMapPermissions(mapUuid),
      fresh: true,
    },
    NO_GRANTS,
  );
  return useMemo(() => ({ grants, error, reloadPermissions }), [grants, error, reloadPermissions]);
}
