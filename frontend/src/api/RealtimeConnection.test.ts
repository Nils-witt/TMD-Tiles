import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { RealtimeConnection, realtimeUrl } from './RealtimeConnection';

describe('RealtimeConnection', () => {
  const opened: string[] = [];

  beforeEach(() => {
    opened.length = 0;
    vi.stubGlobal('location', { protocol: 'https:', host: 'tiles.example' });
    vi.stubGlobal(
      'WebSocket',
      class {
        constructor(url: string) {
          opened.push(url);
        }
      },
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const start = (token: string | null, certificate: boolean) =>
    new RealtimeConnection({
      getToken: () => token,
      certificate,
      onMessage: () => {},
      onOpen: () => {},
    }).start();

  it('passes the token in the query', () => {
    expect(realtimeUrl('a b')).toBe('wss://tiles.example/ws?token=a%20b');
  });

  it('connects without a token only in a certificate session', () => {
    start(null, false);
    expect(opened).toEqual([]);
    start(null, true);
    expect(opened).toEqual(['wss://tiles.example/ws']);
  });
});
