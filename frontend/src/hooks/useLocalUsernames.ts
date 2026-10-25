import { useApi } from './useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from './useApiQuery';
import { useCurrentPermissions } from './useCurrentPermissions';

const NO_USERNAMES: string[] = [];

/** The accounts left over from password login, which can no longer sign in
 * and will be removed in a future version. GET /users/local is admin-only, so
 * it is only asked for admins; everyone else gets an empty list. Kept under
 * the users key, so a realtime user change refreshes it. */
export function useLocalUsernames(): string[] {
  const api = useApi();
  const { isAdmin } = useCurrentPermissions();
  const { data } = useApiQuery(
    {
      queryKey: queryKeys.localUsernames,
      queryFn: () => api.listLocalUsernames(),
      enabled: isAdmin,
    },
    NO_USERNAMES,
  );
  return isAdmin ? data : NO_USERNAMES;
}
