import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { SessionManager } from '../api/SessionManager.ts';
import { ApiClient, ApiError } from '../api/ApiClient.ts';
import { AuthContext, type AuthState } from './AuthContext.ts';
import { ROUTES } from '../routes.ts';

/** A client for the unauthenticated endpoints (login, refresh). */
const anonymousApi = () => new ApiClient({ getToken: () => null });

/** Reads the OIDC callback's hash fragment without touching it, so it is safe
 * to call from a state initializer (which StrictMode runs twice). */
function readOIDCFragment(): {
  token: string;
  username: string;
  refreshToken: string | null;
} | null {
  if (!location.hash) return null;
  const params = new URLSearchParams(location.hash.slice(1));
  const token = params.get('token');
  const username = params.get('username');
  if (!token || !username) return null;
  return { token, username, refreshToken: params.get('refresh_token') };
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [username, setUsername] = useState<string | null>(() => SessionManager.getStoredUsername());
  const [sessionMessage, setSessionMessage] = useState<string | null>(null);
  const [pendingOIDC] = useState(readOIDCFragment);
  const [token, setToken] = useState<string | null>(() => SessionManager.getToken());
  const refreshInFlight = useRef<Promise<boolean> | null>(null);
  const queryClient = useQueryClient();

  useEffect(() => {
    if (!pendingOIDC) return;
    // Drop the fragment so the token never lingers in the URL/history, then
    // store the session; the full-page navigation re-reads it from storage.
    history.replaceState(null, '', location.pathname + location.search);
    SessionManager.setSession(pendingOIDC.token, pendingOIDC.username, pendingOIDC.refreshToken);
    window.location.href = ROUTES.root;
  }, [pendingOIDC]);

  const login = useCallback(
    async (loginUsername: string, password: string, ttlSeconds?: number) => {
      const issued = await anonymousApi().login(loginUsername, password, ttlSeconds);
      SessionManager.setSession(issued.token, issued.username, issued.refreshToken);
      setSessionMessage(null);
      setUsername(issued.username);
      setToken(issued.token);
      return { token: issued.token, username: issued.username };
    },
    [],
  );

  const endSession = useCallback(() => {
    SessionManager.clearSession();
    setUsername(null);
    setToken(null);
    // Cached API data belongs to the user who fetched it: without this the
    // next login would briefly see the previous user's maps, users and groups.
    queryClient.clear();
  }, [queryClient]);

  const logout = useCallback(() => {
    endSession();
    setSessionMessage(null);
  }, [endSession]);

  const expireSession = useCallback(() => {
    // Late failures of requests from a session that already ended (logout,
    // or a previous expiry) must not announce an expiry that didn't happen.
    if (!SessionManager.getToken()) return;
    endSession();
    setSessionMessage(t('auth.sessionExpired'));
  }, [endSession, t]);

  const refreshSession = useCallback((): Promise<boolean> => {
    refreshInFlight.current ??= (async () => {
      const refreshToken = SessionManager.getRefreshToken();
      const sessionUsername = SessionManager.getStoredUsername();
      if (!refreshToken || !sessionUsername) return false;
      try {
        const renewed = await anonymousApi().refresh(refreshToken);
        // The user may have logged out (or in as someone else) while the
        // request was in flight; don't resurrect that session.
        if (SessionManager.getRefreshToken() !== refreshToken) return false;
        SessionManager.setSession(renewed.token, sessionUsername, renewed.refresh_token);
        setToken(renewed.token);
        return true;
      } catch (err) {
        // Only a definite rejection ends the session; a network or server
        // error may pass, so the refresh token is kept for the next try.
        if (err instanceof ApiError && (err.status === 400 || err.status === 401)) return false;
        throw err;
      }
    })().finally(() => {
      refreshInFlight.current = null;
    });
    return refreshInFlight.current;
  }, []);

  const clearSessionMessage = useCallback(() => setSessionMessage(null), []);

  const value = useMemo<AuthState>(
    () => ({
      username,
      isAuthenticated: !!username && !!token,
      token,
      sessionMessage,
      login,
      logout,
      clearSessionMessage,
      refreshSession,
      expireSession,
    }),
    [
      username,
      token,
      sessionMessage,
      login,
      logout,
      clearSessionMessage,
      refreshSession,
      expireSession,
    ],
  );

  if (pendingOIDC) {
    return <div>{t('auth.loadingAuth')}</div>;
  }

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
