import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiClient, ApiError, probeCertificate } from './ApiClient';

const json = (body: unknown, status = 200, contentType = 'application/json') =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': contentType } });

/** The Authorization header of each fetch call so far. */
function sentTokens(fetchMock: ReturnType<typeof vi.fn>): (string | null)[] {
  return fetchMock.mock.calls.map(([, init]) =>
    new Headers((init as RequestInit | undefined)?.headers).get('Authorization'),
  );
}

describe('ApiClient', () => {
  let fetchMock: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('sends the current access token as a bearer token', async () => {
    fetchMock.mockResolvedValueOnce(json([]));
    const api = new ApiClient({ getToken: () => 'abc' });

    await api.listMaps();

    expect(fetchMock).toHaveBeenCalledWith('/maps', expect.anything());
    expect(sentTokens(fetchMock)).toEqual(['Bearer abc']);
  });

  it('sends no Authorization header without a token', async () => {
    fetchMock.mockResolvedValueOnce(json([]));
    const api = new ApiClient({ getToken: () => null });

    await api.listMaps();

    expect(sentTokens(fetchMock)).toEqual([null]);
  });

  it('renews the token once after a 401 and retries with the new one', async () => {
    let token = 'old';
    const refreshSession = vi.fn(async () => {
      token = 'new';
      return true;
    });
    const onSessionExpired = vi.fn();
    fetchMock.mockResolvedValueOnce(new Response('', { status: 401 }));
    fetchMock.mockResolvedValueOnce(json([{ uuid: 'm1' }]));
    const api = new ApiClient({ getToken: () => token, refreshSession, onSessionExpired });

    await expect(api.listMaps()).resolves.toEqual([{ uuid: 'm1' }]);

    expect(refreshSession).toHaveBeenCalledOnce();
    expect(onSessionExpired).not.toHaveBeenCalled();
    expect(sentTokens(fetchMock)).toEqual(['Bearer old', 'Bearer new']);
  });

  it('retries without renewing when another request already renewed the token', async () => {
    let token = 'old';
    const refreshSession = vi.fn(async () => true);
    fetchMock.mockImplementationOnce(async () => {
      token = 'renewed elsewhere';
      return new Response('', { status: 401 });
    });
    fetchMock.mockResolvedValueOnce(json([]));
    const api = new ApiClient({ getToken: () => token, refreshSession });

    await api.listMaps();

    expect(refreshSession).not.toHaveBeenCalled();
    expect(sentTokens(fetchMock)).toEqual(['Bearer old', 'Bearer renewed elsewhere']);
  });

  it('reports the session as expired when it cannot be renewed', async () => {
    const onSessionExpired = vi.fn();
    fetchMock.mockResolvedValue(new Response('', { status: 401 }));
    const api = new ApiClient({
      getToken: () => 'old',
      refreshSession: async () => false,
      onSessionExpired,
    });

    await expect(api.listMaps()).rejects.toEqual(new ApiError('unauthorized', 401));

    expect(onSessionExpired).toHaveBeenCalledOnce();
    expect(fetchMock).toHaveBeenCalledOnce();
  });

  it('reports the session as expired when the retry is refused too', async () => {
    let token = 'old';
    const onSessionExpired = vi.fn();
    fetchMock.mockResolvedValue(new Response('', { status: 401 }));
    const api = new ApiClient({
      getToken: () => token,
      refreshSession: async () => {
        token = 'new';
        return true;
      },
      onSessionExpired,
    });

    await expect(api.listMaps()).rejects.toMatchObject({ status: 401 });

    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(onSessionExpired).toHaveBeenCalledOnce();
  });

  it('leaves the session alone when renewing fails transiently', async () => {
    const onSessionExpired = vi.fn();
    fetchMock.mockResolvedValue(new Response('', { status: 401 }));
    const api = new ApiClient({
      getToken: () => 'old',
      refreshSession: () => Promise.reject(new Error('offline')),
      onSessionExpired,
    });

    await expect(api.listMaps()).rejects.toThrow('offline');

    expect(onSessionExpired).not.toHaveBeenCalled();
  });

  it("turns an RFC 9457 problem into an ApiError with the problem's detail", async () => {
    fetchMock.mockResolvedValueOnce(
      json(
        { title: 'Forbidden', detail: 'tokens need an OIDC sign-in' },
        403,
        'application/problem+json',
      ),
    );
    const api = new ApiClient({ getToken: () => 'abc' });

    await expect(api.listApiTokens()).rejects.toEqual(
      new ApiError('tokens need an OIDC sign-in', 403),
    );
  });

  it('uses the body as the message of any other failed response', async () => {
    fetchMock.mockResolvedValueOnce(new Response('map not found', { status: 404 }));
    const api = new ApiClient({ getToken: () => 'abc' });

    await expect(api.getMap('m1')).rejects.toEqual(new ApiError('map not found', 404));
  });

  it("reads tmd-kit's token wire format", async () => {
    fetchMock.mockResolvedValueOnce(
      json({
        tokens: [
          {
            id: 't1',
            name: 'ci',
            owner: 'sub-1',
            owner_kind: 'user',
            hint: 'tmd_tiles_api_ab…',
            created_at: '2026-12-01T00:00:00Z',
            expires_at: null,
            last_used_at: '2026-12-02T00:00:00Z',
          },
        ],
        max_lifetime_seconds: 31536000,
        login_required: true,
      }),
    );
    const api = new ApiClient({ getToken: () => 'abc' });

    await expect(api.listApiTokens()).resolves.toEqual({
      maxLifetimeSeconds: 31536000,
      loginRequired: true,
      tokens: [
        {
          id: 't1',
          name: 'ci',
          owner: 'sub-1',
          ownerKind: 'user',
          hint: 'tmd_tiles_api_ab…',
          createdAt: '2026-12-01T00:00:00Z',
          expiresAt: undefined,
          lastUsedAt: '2026-12-02T00:00:00Z',
        },
      ],
    });
    expect(fetchMock).toHaveBeenCalledWith('/api/tokens', expect.anything());
  });

  it('sends an MCP token’s grants as scopes', async () => {
    fetchMock.mockResolvedValueOnce(
      json({
        id: 't2',
        name: 'claude',
        owner: 'sub-1',
        owner_kind: 'user',
        hint: 'tmd_tiles_mcp_cd…',
        created_at: '2026-12-01T00:00:00Z',
        expires_at: null,
        last_used_at: null,
        scopes: ['maps:read', 'map:m1'],
        token: 'tmd_tiles_mcp_secret',
      }),
    );
    const api = new ApiClient({ getToken: () => 'abc' });

    const created = await api.createMcpToken({
      name: 'claude',
      expiresAt: null,
      grants: {
        maps: { read: true, write: false, delete: false },
        layers: { read: false, write: false, delete: false },
        geoObjects: { read: false, write: false, delete: false },
        createMaps: false,
        allMaps: false,
        mapIds: ['m1'],
      },
    });

    const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(path).toBe('/api/mcp-tokens');
    expect(init.method).toBe('POST');
    expect(JSON.parse(init.body as string)).toEqual({
      name: 'claude',
      expires_at: null,
      scopes: ['maps:read', 'map:m1'],
    });
    expect(created.token).toBe('tmd_tiles_mcp_secret');
    expect(created.grants.mapIds).toEqual(['m1']);
  });
});

describe('a session that ended while a request was under way', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('neither retries without a token nor ends the session that followed', async () => {
    let token: string | null = 'old';
    const onSessionExpired = vi.fn();
    const fetchMock = vi.fn(async () => {
      token = null;
      return new Response('', { status: 401 });
    });
    vi.stubGlobal('fetch', fetchMock);
    const api = new ApiClient({
      getToken: () => token,
      refreshSession: async () => true,
      onSessionExpired,
    });

    await expect(api.listMaps()).rejects.toBeInstanceOf(ApiError);

    expect(fetchMock).toHaveBeenCalledOnce();
    expect(onSessionExpired).not.toHaveBeenCalled();
  });
});

describe('probeCertificate', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const answer = (res: Response) => vi.stubGlobal('fetch', vi.fn().mockResolvedValue(res));

  it('returns the account the certificate signs in', async () => {
    answer(json({ username: 'ada', canCreate: true, isAdmin: false }));
    await expect(probeCertificate()).resolves.toEqual({ status: 'accepted', username: 'ada' });
  });

  it('tells a certificate without an account from no certificate', async () => {
    answer(new Response('unknown client certificate user\n', { status: 401 }));
    await expect(probeCertificate()).resolves.toEqual({ status: 'unknown' });
    answer(new Response('missing token\n', { status: 401 }));
    await expect(probeCertificate()).resolves.toEqual({ status: 'none' });
  });

  it('rejects when the server cannot tell', async () => {
    answer(new Response('failed to check client certificate', { status: 500 }));
    await expect(probeCertificate()).rejects.toMatchObject({ status: 500 });
  });
});
