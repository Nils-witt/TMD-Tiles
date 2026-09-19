import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { User } from '../../api/types';
import { UsersContext, type UsersData } from './useUsers';

// GET /users is open to every authenticated user (so a map owner can pick a
// username when granting a per-map permission), not just admins.
export function UsersProvider({ children }: { children: ReactNode }) {
  const api = useApi();
  const [users, setUsers] = useState<User[]>([]);

  const reloadUsers = useCallback(async () => {
    setUsers(await api.listUsers());
  }, [api]);

  useEffect(() => {
    let cancelled = false;
    api
      .listUsers()
      .then((data) => {
        if (!cancelled) setUsers(data);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [api]);

  const value = useMemo<UsersData>(() => ({ users, reloadUsers }), [users, reloadUsers]);

  return <UsersContext.Provider value={value}>{children}</UsersContext.Provider>;
}
