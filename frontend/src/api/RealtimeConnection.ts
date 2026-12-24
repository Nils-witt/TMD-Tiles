// The WebSocket to GET /ws, over which the server pushes change notices. It
// owns only the transport: connecting with the current token, reconnecting
// with backoff, and decoding messages. What a message means for the UI is
// decided elsewhere (see realtimeInvalidation.ts).

import type { RealtimeMessage } from './types';

export interface RealtimeConnectionOptions {
  /** The current bearer token, read on every (re)connect. */
  getToken: () => string | null;
  /** Connect without a token: the browser's client certificate signs the user
   * in. Otherwise no token means no session, and the connection doesn't try. */
  certificate: boolean;
  onMessage: (message: RealtimeMessage) => void;
  /** Every time the socket opens, including reconnects. Events sent while it
   * was down are lost, so a caller that has seen a connection before should
   * refetch what it shows. */
  onOpen: () => void;
}

const MIN_RETRY_MS = 1_000;
const MAX_RETRY_MS = 30_000;

/** The URL of the realtime endpoint on this page's origin. A browser
 * WebSocket can't set an Authorization header, so the token goes in the query
 * string, which the server's auth middleware accepts; without one
 * the client certificate counts. */
export function realtimeUrl(token: string | null): string {
  const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const query = token === null ? '' : `?token=${encodeURIComponent(token)}`;
  return `${scheme}//${location.host}/ws${query}`;
}

function parseMessage(data: unknown): RealtimeMessage | null {
  if (typeof data !== 'string') return null;
  try {
    const parsed: unknown = JSON.parse(data);
    if (typeof parsed !== 'object' || parsed === null) return null;
    const { type } = parsed as { type?: unknown };
    return type === 'change' || type === 'resync' ? (parsed as RealtimeMessage) : null;
  } catch {
    return null;
  }
}

export class RealtimeConnection {
  private readonly options: RealtimeConnectionOptions;
  private socket: WebSocket | null = null;
  private retryTimer: ReturnType<typeof setTimeout> | null = null;
  private failures = 0;
  private stopped = true;

  constructor(options: RealtimeConnectionOptions) {
    this.options = options;
  }

  /** Connects, and keeps reconnecting until `stop`. */
  start(): void {
    if (!this.stopped) return;
    this.stopped = false;
    this.connect();
  }

  stop(): void {
    this.stopped = true;
    if (this.retryTimer !== null) clearTimeout(this.retryTimer);
    this.retryTimer = null;
    this.detach();
  }

  private connect(): void {
    const token = this.options.getToken();
    if (!token && !this.options.certificate) return;

    const socket = new WebSocket(realtimeUrl(token));
    this.socket = socket;

    socket.onopen = () => {
      this.failures = 0;
      this.options.onOpen();
    };
    socket.onmessage = (event: MessageEvent) => {
      const message = parseMessage(event.data);
      if (message) this.options.onMessage(message);
    };
    // An error is always followed by a close, which does the retrying.
    socket.onclose = () => {
      this.socket = null;
      this.scheduleReconnect();
    };
  }

  /** Exponential backoff with jitter, so a restarted server isn't hit by every
   * client at the same instant. Retries also cover a token that expired while
   * the tab was idle: once a request renews the session, the next attempt
   * (or the provider, seeing the new token) reconnects with it. */
  private scheduleReconnect(): void {
    if (this.stopped) return;
    const ceiling = Math.min(MAX_RETRY_MS, MIN_RETRY_MS * 2 ** this.failures);
    this.failures += 1;
    this.retryTimer = setTimeout(
      () => {
        this.retryTimer = null;
        this.connect();
      },
      ceiling * (0.5 + Math.random() / 2),
    );
  }

  /** Drops the socket without triggering a reconnect. */
  private detach(): void {
    const socket = this.socket;
    this.socket = null;
    if (!socket) return;
    socket.onmessage = null;
    socket.onclose = null;
    socket.onerror = null;
    // Closing a still-connecting socket makes the browser log an error, so
    // let it finish opening and close it then.
    if (socket.readyState === WebSocket.CONNECTING) socket.onopen = () => socket.close();
    else socket.close();
  }
}
