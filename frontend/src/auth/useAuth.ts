import { createContext, useContext } from 'react';

export interface AuthState {
  username: string | null;
  isAuthenticated: boolean;
  sessionMessage: string | null;
  /** login performs POST /login and, on success, stores the session and
   * returns the issued token (e.g. so the login page can also display it,
   * matching the previous login.html's "show me a token" behavior). */
  login: (
    username: string,
    password: string,
    ttlSeconds?: number,
  ) => Promise<{ token: string; username: string }>;
  logout: () => void;
  /** consumeOIDCRedirect mirrors both previous pages' identical
   * hash-fragment handling: the OIDC callback hands the token (and, for the
   * admin app, the username) back via location.hash rather than a query
   * parameter, so it never reaches a server log or Referer header. */
  clearSessionMessage: () => void;
  token: string | null;
}

export const AuthContext = createContext<AuthState | null>(null);

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used within AuthProvider');
  return ctx;
}
