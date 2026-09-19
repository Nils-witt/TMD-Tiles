import { type ReactNode, useMemo } from 'react';
import { ApiClient } from './ApiClient';
import { useAuth } from '../auth/useAuth.ts';
import { ApiContext } from './useApi';

export function ApiProvider({ children }: { children: ReactNode }) {
  const { token, logout } = useAuth();

  const instance = useMemo(() => {
    return new ApiClient({
      token,
      onClearSession: logout,
    });
  }, [token, logout]);

  return <ApiContext.Provider value={instance}>{children}</ApiContext.Provider>;
}
