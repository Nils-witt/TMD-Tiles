import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { SessionManager } from '../api/SessionManager.ts';
import { ApiClient } from '../api/ApiClient.ts';
import { AuthContext, type AuthState } from './useAuth';

/** Reads the OIDC callback's hash fragment without touching it, so it is safe
 * to call from a state initializer (which StrictMode runs twice). */
function readOIDCFragment(): { token: string; username: string } | null {
  if (!location.hash) return null;
  const params = new URLSearchParams(location.hash.slice(1));
  const token = params.get('token');
  const username = params.get('username');
  if (!token || !username) return null;
  return { token, username };
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [username, setUsername] = useState<string | null>(() => SessionManager.getStoredUsername());
  const [sessionMessage, setSessionMessage] = useState<string | null>(null);
  const [pendingOIDC] = useState(readOIDCFragment);
  const [token, setToken] = useState<string | null>(() => SessionManager.getToken());

  useEffect(() => {
    if (!pendingOIDC) return;
    // Drop the fragment so the token never lingers in the URL/history, then
    // store the session; the full-page navigation re-reads it from storage.
    history.replaceState(null, '', location.pathname + location.search);
    SessionManager.setSession(pendingOIDC.token, pendingOIDC.username);
    window.location.href = '/ui';
  }, [pendingOIDC]);

  const login = useCallback(
    async (loginUsername: string, password: string, ttlSeconds?: number) => {
      const pApi = new ApiClient({
        token: null,
      });
      const issuedToken = await pApi.login(loginUsername, password, ttlSeconds);
      SessionManager.setSession(issuedToken.token, issuedToken.username);
      setUsername(issuedToken.username);
      setToken(issuedToken.token);
      return issuedToken;
    },
    [],
  );

  const logout = useCallback(() => {
    SessionManager.clearSession();
    setUsername(null);
    setToken(null);
  }, []);

  const clearSessionMessage = useCallback(() => setSessionMessage(null), []);

  const value = useMemo<AuthState>(
    () => ({
      username,
      isAuthenticated: !!username && !!SessionManager.getToken(),
      sessionMessage,
      login,
      logout,
      clearSessionMessage,
      token,
    }),
    [username, sessionMessage, login, logout, clearSessionMessage, token],
  );

  if (pendingOIDC) {
    return <div>Loading Auth...</div>;
  }

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
