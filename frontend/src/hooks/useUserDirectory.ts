import { useApi } from './useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from './useApiQuery';
import type { DirectoryUser } from '../api/types';

const NO_USERS: DirectoryUser[] = [];

/** Every username, for admins and map owners to pick whom to share a map
 * with. The full GET /users list, with permissions, is admin-only. */
export function useUserDirectory(): DirectoryUser[] {
  const api = useApi();
  const { data: users } = useApiQuery(
    { queryKey: queryKeys.userDirectory, queryFn: () => api.listUserDirectory() },
    NO_USERS,
  );
  return users;
}
