import { type ReactNode, useMemo } from 'react';
import { ApiClient } from '../api/ApiClient';
import { SessionManager } from '../api/SessionManager';
import { useAuth } from '../hooks/useAuth.ts';
import { ApiContext } from './ApiContext.ts';

export function ApiProvider({ children }: { children: ReactNode }) {
  const { refreshSession, expireSession } = useAuth();

  // Both callbacks are stable, so this is one client for the app's lifetime:
  // it reads the token per request, so logging in or renewing the session
  // doesn't hand every consumer a new client (and re-run their fetches).
  const instance = useMemo(() => {
    return new ApiClient({
      getToken: () => SessionManager.getToken(),
      refreshSession,
      onSessionExpired: expireSession,
    });
  }, [refreshSession, expireSession]);

  return <ApiContext.Provider value={instance}>{children}</ApiContext.Provider>;
}
