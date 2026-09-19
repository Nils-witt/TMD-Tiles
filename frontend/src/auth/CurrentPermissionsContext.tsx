import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../api/useApi';
import { CurrentPermissionsContext, type CurrentPermissionsData } from './useCurrentPermissions';

export function CurrentPermissionsProvider({ children }: { children: ReactNode }) {
  const api = useApi();
  const [isAdmin, setIsAdmin] = useState(false);

  useEffect(() => {
    // GET /permissions/me returns the caller's own effective (group-merged)
    // permissions — the same isAdmin value every admin-only route on the
    // server actually checks, unlike a user's own /users row, which only
    // carries their personal isAdmin flag and misses admin rights granted
    // through a group they belong to.
    api
      .getCurrentPermissions()
      .then((perms) => setIsAdmin(!!perms.isAdmin))
      .catch(() => setIsAdmin(false));
  }, [api]);

  const value = useMemo<CurrentPermissionsData>(() => ({ isAdmin }), [isAdmin]);

  return (
    <CurrentPermissionsContext.Provider value={value}>
      {children}
    </CurrentPermissionsContext.Provider>
  );
}
