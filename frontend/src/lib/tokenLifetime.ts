/** Lifetimes offered for a new MCP or API token, in days; 0 means "until
 * revoked". */
export const TOKEN_LIFETIMES = [30, 90, 365, 0] as const;
export type TokenLifetime = (typeof TOKEN_LIFETIMES)[number];

export const DEFAULT_TOKEN_LIFETIME: TokenLifetime = 365;

const DAY_MS = 24 * 60 * 60 * 1000;

/** The ISO expiry for a token created now, or null for one that never expires. */
export function tokenExpiresAt(lifetime: TokenLifetime, now = Date.now()): string | null {
  return lifetime === 0 ? null : new Date(now + lifetime * DAY_MS).toISOString();
}
