import { createContext } from 'react';

export interface AuthState {
  /** A display name for the signed-in user from the provider's ID token, or
   * null with no session. Compare accounts with the server's name instead
   * (`useCurrentPermissions().username`). */
  username: string | null;
  isAuthenticated: boolean;
  /** The current access token, or null with no session. Changes when the
   * token is renewed, for consumers (the realtime connection) that must
   * re-authenticate with the new one. */
  token: string | null;
  /** The current access token, read when a request is sent. Stable across
   * renders and always current, even right after a renewal. */
  getToken: () => string | null;
  /** Set when the session ended on its own (expired and could not be
   * renewed), so the login page can say why. Cleared by `login` and
   * `logout`. */
  sessionMessage: string | null;
  /** Sends the browser to the OpenID provider; after signing in the user
   * comes back to `from` (an app path) via the callback route. */
  login: (from?: string | null) => Promise<void>;
  /** Finishes the sign-in on the callback route; resolves the app path the
   * user started from. */
  completeLogin: () => Promise<string | null>;
  /** Ends the session on the user's request, and at the provider if it
   * supports that. */
  logout: () => Promise<void>;
  /** Renews the access token with the refresh token. Concurrent calls share
   * one renewal. Resolves false if there is nothing to renew with or the
   * provider refused; rejects on a transient failure (offline), which
   * leaves the session alone. Stable across renders. */
  refreshSession: () => Promise<boolean>;
  /** Ends a session the server no longer accepts and remembers why in
   * `sessionMessage`. Does nothing if there is no session. Stable across
   * renders. */
  expireSession: () => void;
}

export const AuthContext = createContext<AuthState | null>(null);
