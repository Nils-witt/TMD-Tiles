import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';
import type { User } from '../../api/types';

export interface UsersData {
  users: User[];
  reloadUsers: () => Promise<void>;
}

const NO_USERS: User[] = [];

// GET /users is open to every authenticated user (so a map owner can pick a
// username when granting a per-map permission), not just admins.
export function useUsers(): UsersData {
  const api = useApi();
  const { data: users, reload: reloadUsers } = useApiQuery(
    { queryKey: queryKeys.users, queryFn: () => api.listUsers() },
    NO_USERS,
  );
  return useMemo(() => ({ users, reloadUsers }), [users, reloadUsers]);
}
