import { createContext } from 'react';

export interface AuthState {
  username: string | null;
  isAuthenticated: boolean;
  /** The current bearer token, or null with no session. Changes when the
   * session is renewed, for consumers (the realtime connection) that must
   * re-authenticate with the new one. */
  token: string | null;
  /** Set when the session ended on its own (expired and could not be
   * renewed), so the login page can say why. Cleared by `logout` and
   * `clearSessionMessage`. */
  sessionMessage: string | null;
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
