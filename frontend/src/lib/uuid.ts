/**
 * Returns a fresh RFC 9562 UUIDv7: a 48-bit big-endian Unix millisecond
 * timestamp followed by random bits. The server only accepts v7 ids for new
 * API keys (it keeps the primary-key index time-ordered), and
 * `crypto.randomUUID()` only produces v4, so build one by hand.
 */
export function uuidv7(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  const ms = Date.now();
  for (let i = 0; i < 6; i++) {
    bytes[i] = Math.floor(ms / 2 ** (8 * (5 - i))) & 0xff;
  }
  bytes[6] = (bytes[6]! & 0x0f) | 0x70; // version 7
  bytes[8] = (bytes[8]! & 0x3f) | 0x80; // RFC 9562 variant
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

const UUIDV7_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

/** Reports whether s is a UUIDv7, matching the server's API key id check. */
export function isUuidV7(s: string): boolean {
  return UUIDV7_RE.test(s.trim());
}
