export interface RemoteFormValues {
  name: string;
  baseUrl: string;
  remoteApiKeyId: string;
  /** Kept as typed; see `parsePollInterval`. */
  pollIntervalSec: string;
}

/** The poll interval as a whole number of seconds >= 1, or null if the text isn't one. */
export function parsePollInterval(text: string): number | null {
  const n = Number(text);
  return Number.isInteger(n) && n >= 1 ? n : null;
}
