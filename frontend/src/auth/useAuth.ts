import { createContext, useContext } from 'react';

export interface AuthState {
  username: string | null;
  isAuthenticated: boolean;
  /** Set when the session ended on its own (expired and could not be
   * renewed), so the login page can say why. Cleared by `logout` and
   * `clearSessionMessage`. */
  sessionMessage: string | null;
  /** login performs POST /login and, on success, stores the session and
   * returns the issued token (e.g. so the login page can also display it,
   * matching the previous login.html's "show me a token" behavior). */
  login: (
    username: string,
    password: string,
    ttlSeconds?: number,
  ) => Promise<{ token: string; username: string }>;
  /** Ends the session on the user's request. */
  logout: () => void;
  clearSessionMessage: () => void;
  /** Exchanges the stored refresh token for a new session. Concurrent calls
   * share one exchange (refresh tokens are single-use). Resolves false if
   * there is nothing to renew or the server rejected it; rejects on a
   * transient failure. Stable across renders. */
  refreshSession: () => Promise<boolean>;
  /** Ends a session the server no longer accepts and remembers why in
   * `sessionMessage`. Does nothing if there is no session. Stable across
   * renders. */
  expireSession: () => void;
}

export const AuthContext = createContext<AuthState | null>(null);

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used within AuthProvider');
  return ctx;
}
