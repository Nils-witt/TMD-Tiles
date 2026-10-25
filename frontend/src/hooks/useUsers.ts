import { useMemo } from 'react';
import { useApi } from './useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from './useApiQuery';
import type { User } from '../api/types';

export interface UsersData {
  users: User[];
  reloadUsers: () => Promise<void>;
}

const NO_USERS: User[] = [];

// GET /users is admin-only. Map owners pick whom to share with from
// useUserDirectory instead.
export function useUsers(): UsersData {
  const api = useApi();
  const { data: users, reload: reloadUsers } = useApiQuery(
    { queryKey: queryKeys.users, queryFn: () => api.listUsers() },
    NO_USERS,
  );
  return useMemo(() => ({ users, reloadUsers }), [users, reloadUsers]);
}
