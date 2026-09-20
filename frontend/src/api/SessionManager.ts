const TOKEN_KEY = 'tileserve_token';
const USER_KEY = 'tileserve_username';
const REFRESH_TOKEN_KEY = 'tileserve_refresh_token';

export class SessionManager {
  static getToken(): string | null {
    return sessionStorage.getItem(TOKEN_KEY);
  }

  static getStoredUsername(): string | null {
    return sessionStorage.getItem(USER_KEY);
  }

  static getRefreshToken(): string | null {
    return sessionStorage.getItem(REFRESH_TOKEN_KEY);
  }

  /** Stores the session. Without a `refreshToken` the session simply can't be
   * renewed and ends when the token expires. */
  static setSession(token: string, username: string, refreshToken?: string | null): void {
    sessionStorage.setItem(TOKEN_KEY, token);
    sessionStorage.setItem(USER_KEY, username);
    if (refreshToken) sessionStorage.setItem(REFRESH_TOKEN_KEY, refreshToken);
    else sessionStorage.removeItem(REFRESH_TOKEN_KEY);
  }

  static clearSession(): void {
    sessionStorage.removeItem(TOKEN_KEY);
    sessionStorage.removeItem(USER_KEY);
    sessionStorage.removeItem(REFRESH_TOKEN_KEY);
  }
}
