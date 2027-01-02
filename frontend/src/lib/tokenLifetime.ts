/** Lifetimes offered for a new MCP or API token, in days; 0 means the longest
 * the server allows, or "until revoked" if it sets no limit. */
export const TOKEN_LIFETIMES = [30, 90, 365, 0] as const;
export type TokenLifetime = (typeof TOKEN_LIFETIMES)[number];

export const DEFAULT_TOKEN_LIFETIME: TokenLifetime = 365;

const DAY_MS = 24 * 60 * 60 * 1000;

/** The ISO expiry for a token created now, or null for the longest allowed. */
export function tokenExpiresAt(lifetime: TokenLifetime, now = Date.now()): string | null {
  return lifetime === 0 ? null : new Date(now + lifetime * DAY_MS).toISOString();
}

/** The longest a new token may be valid, in words: whole days, or hours below one. */
export function fmtMaxLifetime(seconds: number): string {
  const days = Math.floor(seconds / 86400);
  if (days >= 1) return days === 1 ? '1 day' : `${days} days`;
  const hours = Math.max(1, Math.floor(seconds / 3600));
  return hours === 1 ? '1 hour' : `${hours} hours`;
}

/** The lifetimes of `days` the server allows. 0 stands for the longest: sent
 * without an expiry, which the server takes as its own maximum, so a clock
 * that is ahead here can't exceed it. */
export function allowedLifetimes<T extends number>(
  days: readonly T[],
  maxSeconds: number | null,
): T[] {
  return days.filter((d) => maxSeconds === null || d * 86400 < maxSeconds);
}

/** What to call a lifetime. */
export function lifetimeLabel(days: number, maxSeconds: number | null): string {
  if (days !== 0) return `In ${days} days`;
  return maxSeconds === null ? 'Never' : `In ${fmtMaxLifetime(maxSeconds)} (maximum)`;
}
