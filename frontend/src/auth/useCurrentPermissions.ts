import { useMemo } from 'react';
import { useApi } from '../api/useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from '../api/useApiQuery';
import type { CurrentPermissions } from '../api/types';

export interface CurrentPermissionsData {
  isAdmin: boolean;
  /** True until the first /permissions/me response for the current session. */
  loading: boolean;
}

const NO_PERMISSIONS: CurrentPermissions = { isAdmin: false };

// GET /permissions/me returns the caller's own effective (group-merged)
// permissions — the same isAdmin value every admin-only route on the
// server actually checks, unlike a user's own /users row, which only
// carries their personal isAdmin flag and misses admin rights granted
// through a group they belong to. A failed request counts as "not admin".
export function useCurrentPermissions(): CurrentPermissionsData {
  const api = useApi();
  const { data, loading } = useApiQuery(
    { queryKey: queryKeys.currentPermissions, queryFn: () => api.getCurrentPermissions() },
    NO_PERMISSIONS,
  );
  return useMemo(() => ({ isAdmin: !!data.isAdmin, loading }), [data, loading]);
}
