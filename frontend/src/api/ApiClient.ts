// The one place that talks to the tile server HTTP API. It owns:
//   - request plumbing (auth header, JSON bodies, error mapping). On a 401 it
//     first asks for the access token to be renewed (with the provider's
//     refresh token, see ApiClientOptions.refreshSession) and retries the
//     request once; only if that fails is the session reported as expired,
//   - one typed method per endpoint, so callers never build URLs or
//     serialize bodies themselves.
// The session itself (signing in at the provider, where the tokens are kept,
// when it ends) belongs to the AuthProvider; the client only reads it through
// the options below.

import type { GeoJSON } from 'geojson';
import type {
  AccountPermissions,
  Address,
  ApiKey,
  ApiKeyScope,
  ApiToken,
  ApiTokenInput,
  CreatedMcpToken,
  CreatedApiToken,
  AuditLogEntry,
  AuditLogQuery,
  CurrentPermissions,
  DirectoryGroup,
  DirectoryUser,
  GeneratedKeyPair,
  GeoObject,
  GeoObjectGroup,
  Group,
  GroupInput,
  KitToken,
  MapAlias,
  MapBounds,
  MapGrant,
  MapGroupPermission,
  MapInput,
  MapDetail,
  MapLayer,
  MapPermission,
  MapSummary,
  MapVersion,
  McpScope,
  McpToken,
  McpTokenGrants,
  NearbyAddress,
  RemoteMap,
  SyncLogEntry,
  SyncRemote,
  SyncRemoteInput,
  UIConfig,
  User,
  VersionInfo,
  TokenList,
} from './types';
import { grantsToScopes, scopesToGrants } from '../lib/mcpTokenGrants';

export class ApiError extends Error {
  /** HTTP status of the failed response; 0 if there was none. */
  readonly status: number;

  constructor(message: string, status = 0) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

export interface UploadProgress {
  loaded: number;
  total: number;
}

export interface UploadResult {
  ok: boolean;
  status: number;
  unauthorized: boolean;
  errorText?: string;
  /** The upload was aborted through its AbortSignal. */
  cancelled?: boolean;
}

export interface ApiClientOptions {
  /** The current bearer token. Read on every request, so a renewed token is
   * picked up without recreating the client. */
  getToken: () => string | null;
  /** Renews the access token after a 401. Resolves true if a new token is
   * in place, false if the session can't be renewed (no refresh token, or
   * the provider refused it); rejects on a transient failure (offline, the
   * provider unreachable), which leaves the session alone. */
  refreshSession?: () => Promise<boolean>;
  /** Called when the server rejects the session and it can't be renewed. */
  onSessionExpired?: () => void;
}

const enc = encodeURIComponent;

const API_TOKENS_PATH = '/api/tokens';
const MCP_TOKENS_PATH = '/api/mcp-tokens';
const serviceAccountTokensPath = (name: string) => `/api/service-accounts/${enc(name)}/tokens`;

/** A token as tmd-kit's token routes send it. */
interface KitTokenWire {
  id: string;
  name: string;
  owner: string;
  owner_kind: string;
  hint: string;
  created_at: string;
  expires_at: string | null;
  last_used_at: string | null;
}

interface KitTokenListWire<W> {
  tokens: W[];
  max_lifetime_seconds: number | null;
  login_required: boolean;
}

interface KitMcpTokenWire extends KitTokenWire {
  scopes: string[];
}

function fromTokenWire(w: KitTokenWire): KitToken {
  return {
    id: w.id,
    name: w.name,
    owner: w.owner,
    ownerKind: w.owner_kind,
    hint: w.hint,
    createdAt: w.created_at,
    expiresAt: w.expires_at ?? undefined,
    lastUsedAt: w.last_used_at ?? undefined,
  };
}

function fromTokenListWire<W, T>(list: KitTokenListWire<W>, from: (w: W) => T): TokenList<T> {
  return {
    tokens: list.tokens.map(from),
    maxLifetimeSeconds: list.max_lifetime_seconds,
    loginRequired: list.login_required,
  };
}

function fromMcpTokenWire(w: KitMcpTokenWire): McpToken {
  return { ...fromTokenWire(w), scopes: w.scopes, grants: scopesToGrants(w.scopes) };
}

/** The message of a failed response: an RFC 9457 problem's detail (as
 * tmd-kit's routes answer), else the body as it is. */
async function errorText(res: Response): Promise<string> {
  const text = await res.text();
  if (res.headers.get('Content-Type')?.startsWith('application/problem+json')) {
    try {
      const problem = JSON.parse(text) as { detail?: string; title?: string };
      return problem.detail || problem.title || text;
    } catch {
      return text;
    }
  }
  return text;
}

/** GET /ui-config, which the UI needs before anyone can sign in. */
export async function fetchUIConfig(): Promise<UIConfig> {
  const res = await fetch('/ui-config');
  if (!res.ok) {
    throw new ApiError(
      (await res.text()) || `loading the sign-in settings failed with status ${res.status}`,
      res.status,
    );
  }
  return (await res.json()) as UIConfig;
}

/** Whether the server takes the browser's client certificate for a sign-in:
 * for the account `username`, for no account it knows, or not at all (no
 * certificate, or no proxy that verifies one). */
export type CertificateProbe =
  { status: 'accepted'; username: string } | { status: 'unknown' } | { status: 'none' };

/** Asks the server who a request without a token comes from. Rejects if it
 * can't tell. */
export async function probeCertificate(): Promise<CertificateProbe> {
  const res = await fetch('/permissions/me', { cache: 'no-store' });
  if (res.ok) {
    const { username } = (await res.json()) as CurrentPermissions;
    return { status: 'accepted', username };
  }
  const text = await errorText(res);
  if (res.status !== 401) {
    throw new ApiError(text || `request failed with status ${res.status}`, res.status);
  }
  // The server's words for a certificate that names no account
  // (delivery/http/auth/certificate.go).
  return { status: text.trim() === 'unknown client certificate user' ? 'unknown' : 'none' };
}

export class ApiClient {
  private options: ApiClientOptions;

  constructor(options: ApiClientOptions) {
    this.options = options;
  }

  // ---- request plumbing --------------------------------------------------

  private fetchAuthorized(path: string, options: RequestInit, token: string | null) {
    const headers = new Headers(options.headers);
    if (token) headers.set('Authorization', 'Bearer ' + token);
    return fetch(path, { ...options, headers });
  }

  /** After a 401 for a request sent with `sentToken`: whether it is worth
   * retrying, i.e. the token was already renewed meanwhile by another
   * request, or renewing it now succeeds. Rejects if renewing failed
   * transiently (network, server error). Once the token is gone it isn't:
   * without one, the retry could act as the client certificate's account. */
  private async tokenRenewedSince(sentToken: string | null): Promise<boolean> {
    const current = this.options.getToken();
    if (current !== sentToken) return current !== null;
    return (await this.options.refreshSession?.()) ?? false;
  }

  /** Reports the session of a request refused with `sentToken` as expired,
   * unless it has already ended and another one may have taken its place. */
  private reportExpired(sentToken: string | null) {
    if (this.options.getToken() === sentToken) this.options.onSessionExpired?.();
  }

  /** Attaches the bearer token; on a 401 renews the session and retries once,
   * and if that isn't possible reports the session as expired. Throws an
   * ApiError carrying the response text and status on any other non-OK. */
  private async request(path: string, options: RequestInit = {}): Promise<Response> {
    let sentToken = this.options.getToken();
    let res = await this.fetchAuthorized(path, options, sentToken);

    if (res.status === 401 && (await this.tokenRenewedSince(sentToken))) {
      sentToken = this.options.getToken();
      res = await this.fetchAuthorized(path, options, sentToken);
    }

    if (res.status === 401) {
      this.reportExpired(sentToken);
      throw new ApiError('unauthorized', 401);
    }

    if (!res.ok) {
      const text = await errorText(res);
      throw new ApiError(text || `request failed with status ${res.status}`, res.status);
    }

    return res;
  }

  private async getJson<T>(path: string): Promise<T> {
    const res = await this.request(path);
    return (await res.json()) as T;
  }

  private sendJson(path: string, method: string, body: unknown): Promise<Response> {
    return this.request(path, {
      method,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
  }

  private async sendJsonForJson<T>(path: string, method: string, body: unknown): Promise<T> {
    const res = await this.sendJson(path, method, body);
    return (await res.json()) as T;
  }

  private async del(path: string): Promise<void> {
    await this.request(path, { method: 'DELETE' });
  }

  // ---- unauthenticated ---------------------------------------------------

  private async getPublicJson<T>(path: string): Promise<T> {
    const res = await fetch(path);
    if (!res.ok) throw new ApiError(`request failed with status ${res.status}`, res.status);
    return (await res.json()) as T;
  }

  getVersion(): Promise<VersionInfo> {
    return this.getPublicJson('/version');
  }

  /** Searches the address server's addresses; only works when
   * `VersionInfo.addressServerAvailable` is set. */
  searchAddresses(q: string, limit = 10): Promise<Address[]> {
    const params = new URLSearchParams({ q, limit: String(limit) });
    return this.getJson(`/address-search?${params.toString()}`);
  }

  /** The addresses nearest to a point, nearest first; only works when
   * `VersionInfo.addressServerAvailable` is set. */
  reverseGeocode(latitude: number, longitude: number, limit = 5): Promise<NearbyAddress[]> {
    const params = new URLSearchParams({
      lat: String(latitude),
      lon: String(longitude),
      limit: String(limit),
    });
    return this.getJson(`/address-reverse?${params.toString()}`);
  }

  // ---- current user / server --------------------------------------------

  /** The caller's own effective (group-merged) permissions. */
  getCurrentPermissions(): Promise<CurrentPermissions> {
    return this.getJson('/permissions/me');
  }

  getServerPublicKey(): Promise<{ publicKeyPem: string }> {
    return this.getJson('/server/public-key');
  }

  generateKeyPair(): Promise<GeneratedKeyPair> {
    return this.sendJsonForJson('/keys/generate', 'POST', {});
  }

  // ---- maps --------------------------------------------------------------

  listMaps(): Promise<MapSummary[]> {
    return this.getJson('/maps');
  }

  /** One map, with the outcome of its last address sync. */
  getMap(mapUuid: string): Promise<MapDetail> {
    return this.getJson(`/maps/${mapUuid}`);
  }

  async createMap(input: MapInput): Promise<void> {
    await this.sendJson('/maps', 'POST', input);
  }

  /** Copies a map with its versions, geo objects, layers, aliases and (where the
   * caller may see them) permissions; returns the new map. */
  copyMap(mapUuid: string, name: string): Promise<MapSummary> {
    return this.sendJsonForJson(`/maps/${mapUuid}/copy`, 'POST', { name });
  }

  async updateMap(mapUuid: string, input: MapInput): Promise<void> {
    await this.sendJson(`/maps/${mapUuid}`, 'PUT', input);
  }

  deleteMap(mapUuid: string): Promise<void> {
    return this.del(`/maps/${mapUuid}`);
  }

  async transferMapOwner(mapUuid: string, owner: string): Promise<void> {
    await this.sendJson(`/maps/${mapUuid}/owner`, 'PUT', { owner });
  }

  listMapVersions(mapUuid: string): Promise<MapVersion[]> {
    return this.getJson(`/maps/${mapUuid}/versions`);
  }

  getMapBounds(mapUuid: string, version: string): Promise<MapBounds> {
    return this.getJson(`/maps/${mapUuid}/version/${enc(version)}/bounds`);
  }

  deleteMapVersion(mapUuid: string, version: string): Promise<void> {
    return this.del(`/maps/${mapUuid}/version/${enc(version)}`);
  }

  async downloadMapVersion(mapUuid: string, version: string): Promise<Blob> {
    const res = await this.request(`/maps/${mapUuid}/version/${enc(version)}/download`);
    return res.blob();
  }

  /** Tile URL template for a map version. It carries no credentials; the
   * map library adds them per request via `authorizeTileRequest`. */
  mapTileUrl(mapUuid: string, version: string): string {
    return window.location.origin + `/maps/${mapUuid}/version/${enc(version)}/{z}/{x}/{y}.png`;
  }

  /** For MapLibre's `transformRequest`: attaches the access token as an
   * Authorization header (keeping it out of URLs, access logs and Referer),
   * and only to requests to this server. */
  authorizeTileRequest(url: string): { url: string; headers?: Record<string, string> } {
    const token = this.options.getToken();
    if (!token || !url.startsWith(window.location.origin + '/')) return { url };
    return { url, headers: { Authorization: 'Bearer ' + token } };
  }

  /** XHR-based upload with progress events: fetch() can't report upload
   * progress. Resolves (never rejects) with the outcome; aborting `signal`
   * cancels the transfer and resolves with `cancelled`. A 401 renews the
   * session and retries once, like any other request. */
  async uploadMapVersion(
    mapUuid: string,
    file: File,
    onProgress: (progress: UploadProgress) => void,
    signal?: AbortSignal,
  ): Promise<UploadResult> {
    let sentToken = this.options.getToken();
    let result = await this.sendUpload(mapUuid, file, sentToken, onProgress, signal);

    if (result.unauthorized) {
      let renewed: boolean;
      try {
        renewed = await this.tokenRenewedSince(sentToken);
      } catch {
        return { ok: false, status: 0, unauthorized: false, errorText: 'could not renew session' };
      }
      if (renewed) {
        sentToken = this.options.getToken();
        result = await this.sendUpload(mapUuid, file, sentToken, onProgress, signal);
      }
    }

    if (result.unauthorized) this.reportExpired(sentToken);
    return result;
  }

  private sendUpload(
    mapUuid: string,
    file: File,
    token: string | null,
    onProgress: (progress: UploadProgress) => void,
    signal?: AbortSignal,
  ): Promise<UploadResult> {
    return new Promise((resolve) => {
      if (signal?.aborted) {
        resolve({ ok: false, status: 0, unauthorized: false, cancelled: true });
        return;
      }
      const xhr = new XMLHttpRequest();
      const abort = () => xhr.abort();
      signal?.addEventListener('abort', abort, { once: true });
      const finish = (result: UploadResult) => {
        signal?.removeEventListener('abort', abort);
        resolve(result);
      };
      xhr.open('POST', `/maps/${mapUuid}/upload`);
      if (token) xhr.setRequestHeader('Authorization', 'Bearer ' + token);
      xhr.setRequestHeader('Content-Type', file.type || 'application/octet-stream');

      xhr.upload.onprogress = (e) => {
        if (!e.lengthComputable) return;
        onProgress({ loaded: e.loaded, total: e.total });
      };

      xhr.onload = () => {
        if (xhr.status === 401) {
          finish({ ok: false, status: xhr.status, unauthorized: true });
          return;
        }
        if (xhr.status < 200 || xhr.status >= 300) {
          finish({
            ok: false,
            status: xhr.status,
            unauthorized: false,
            errorText: xhr.responseText,
          });
          return;
        }
        finish({ ok: true, status: xhr.status, unauthorized: false });
      };

      xhr.onerror = () => {
        finish({ ok: false, status: 0, unauthorized: false, errorText: 'upload failed' });
      };

      xhr.onabort = () => {
        finish({ ok: false, status: 0, unauthorized: false, cancelled: true });
      };

      xhr.send(file);
    });
  }

  // ---- map aliases -------------------------------------------------------

  listMapAliases(mapUuid: string): Promise<MapAlias[]> {
    return this.getJson(`/maps/${mapUuid}/aliases`);
  }

  async setMapAlias(mapUuid: string, alias: string, version: string): Promise<void> {
    await this.sendJson(`/maps/${mapUuid}/aliases/${enc(alias)}`, 'PUT', { version });
  }

  deleteMapAlias(mapUuid: string, alias: string): Promise<void> {
    return this.del(`/maps/${mapUuid}/aliases/${enc(alias)}`);
  }

  // ---- map permissions ---------------------------------------------------

  listMapPermissions(mapUuid: string): Promise<MapPermission[]> {
    return this.getJson(`/maps/${mapUuid}/permissions`);
  }

  async setMapPermission(mapUuid: string, username: string, grant: MapGrant): Promise<void> {
    await this.sendJson(`/maps/${mapUuid}/permissions/${enc(username)}`, 'PUT', grant);
  }

  deleteMapPermission(mapUuid: string, username: string): Promise<void> {
    return this.del(`/maps/${mapUuid}/permissions/${enc(username)}`);
  }

  listMapGroupPermissions(mapUuid: string): Promise<MapGroupPermission[]> {
    return this.getJson(`/maps/${mapUuid}/group-permissions`);
  }

  async setMapGroupPermission(mapUuid: string, groupId: string, grant: MapGrant): Promise<void> {
    await this.sendJson(`/maps/${mapUuid}/group-permissions/${enc(groupId)}`, 'PUT', grant);
  }

  deleteMapGroupPermission(mapUuid: string, groupId: string): Promise<void> {
    return this.del(`/maps/${mapUuid}/group-permissions/${enc(groupId)}`);
  }

  // ---- geo objects -------------------------------------------------------

  private geoObjectsPath(mapUuid: string, version: string, suffix = ''): string {
    return `/maps/${mapUuid}/version/${enc(version)}/geo-objects${suffix}`;
  }

  listGeoObjects(mapUuid: string, version: string): Promise<GeoObject[]> {
    return this.getJson(this.geoObjectsPath(mapUuid, version));
  }

  async createGeoObject(
    mapUuid: string,
    version: string,
    payload: Partial<GeoObject>,
  ): Promise<void> {
    await this.sendJson(this.geoObjectsPath(mapUuid, version), 'POST', payload);
  }

  async updateGeoObject(
    mapUuid: string,
    version: string,
    id: string,
    payload: Partial<GeoObject>,
  ): Promise<void> {
    await this.sendJson(this.geoObjectsPath(mapUuid, version, '/' + id), 'PUT', payload);
  }

  deleteGeoObject(mapUuid: string, version: string, id: string): Promise<void> {
    return this.del(this.geoObjectsPath(mapUuid, version, '/' + id));
  }

  // ---- map layers --------------------------------------------------------

  private layersPath(mapUuid: string, version: string, name?: string): string {
    const base = `/maps/${mapUuid}/version/${enc(version)}/layers`;
    return name === undefined ? base : `${base}/${enc(name)}`;
  }

  listMapLayers(mapUuid: string, version: string): Promise<MapLayer[]> {
    return this.getJson(this.layersPath(mapUuid, version));
  }

  /** The GeoJSON document of one layer. */
  getMapLayer(mapUuid: string, version: string, name: string): Promise<GeoJSON> {
    return this.getJson(this.layersPath(mapUuid, version, name));
  }

  /** Creates the layer, or replaces its document if the name is taken. The
   * server rejects a body that isn't GeoJSON. `color` (`#rrggbb`) is the
   * layer's new color; without it a replaced layer keeps its color. */
  async putMapLayer(
    mapUuid: string,
    version: string,
    name: string,
    geoJson: string,
    color?: string,
  ): Promise<MapLayer> {
    const query = color ? `?${new URLSearchParams({ color })}` : '';
    const res = await this.request(this.layersPath(mapUuid, version, name) + query, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/geo+json' },
      body: geoJson,
    });
    return (await res.json()) as MapLayer;
  }

  /** Sets the color (`#rrggbb`) of an existing layer, or removes it with null. */
  setMapLayerColor(
    mapUuid: string,
    version: string,
    name: string,
    color: string | null,
  ): Promise<MapLayer> {
    return this.sendJsonForJson(`${this.layersPath(mapUuid, version, name)}/color`, 'PUT', {
      color,
    });
  }

  deleteMapLayer(mapUuid: string, version: string, name: string): Promise<void> {
    return this.del(this.layersPath(mapUuid, version, name));
  }

  // ---- geo object groups --------------------------------------------------

  private geoObjectGroupsPath(mapUuid: string, version: string, name?: string): string {
    const base = `/maps/${mapUuid}/version/${enc(version)}/geo-object-groups`;
    return name === undefined ? base : `${base}/${enc(name)}`;
  }

  listGeoObjectGroups(mapUuid: string, version: string): Promise<GeoObjectGroup[]> {
    return this.getJson(this.geoObjectGroupsPath(mapUuid, version));
  }

  /** Creates the group, or updates its color if the name is taken. `color`
   * (`#rrggbb`) is the group's new color; without it a replaced group keeps
   * its color and a new one has none. */
  putGeoObjectGroup(
    mapUuid: string,
    version: string,
    name: string,
    color?: string,
  ): Promise<GeoObjectGroup> {
    const query = color ? `?${new URLSearchParams({ color })}` : '';
    return this.sendJsonForJson(
      this.geoObjectGroupsPath(mapUuid, version, name) + query,
      'PUT',
      {},
    );
  }

  /** Sets the color (`#rrggbb`) of an existing group, or removes it with null. */
  setGeoObjectGroupColor(
    mapUuid: string,
    version: string,
    name: string,
    color: string | null,
  ): Promise<GeoObjectGroup> {
    return this.sendJsonForJson(
      `${this.geoObjectGroupsPath(mapUuid, version, name)}/color`,
      'PUT',
      {
        color,
      },
    );
  }

  deleteGeoObjectGroup(mapUuid: string, version: string, name: string): Promise<void> {
    return this.del(this.geoObjectGroupsPath(mapUuid, version, name));
  }

  // ---- users -------------------------------------------------------------

  /** GET /users (admin-only): every account with its permissions. */
  listUsers(): Promise<User[]> {
    return this.getJson('/users');
  }

  /** GET /users/directory (admins and map owners): every username, for
   * picking whom to share a map with. */
  listUserDirectory(): Promise<DirectoryUser[]> {
    return this.getJson('/users/directory');
  }

  async updateUser(username: string, input: AccountPermissions): Promise<void> {
    await this.sendJson(`/users/${enc(username)}`, 'PUT', input);
  }

  deleteUser(username: string): Promise<void> {
    return this.del(`/users/${enc(username)}`);
  }

  // ---- API keys ----------------------------------------------------------

  listApiKeys(username: string): Promise<ApiKey[]> {
    return this.getJson(`/users/${enc(username)}/api-keys`);
  }

  createApiKey(
    username: string,
    input: { id: string; name: string; publicKeyPem: string },
  ): Promise<ApiKey> {
    return this.sendJsonForJson(`/users/${enc(username)}/api-keys`, 'POST', input);
  }

  deleteApiKey(username: string, keyId: string): Promise<void> {
    return this.del(`/users/${enc(username)}/api-keys/${keyId}`);
  }

  listApiKeyScopes(username: string, keyId: string): Promise<ApiKeyScope[]> {
    return this.getJson(`/users/${enc(username)}/api-keys/${keyId}/scopes`);
  }

  async setApiKeyScope(
    username: string,
    keyId: string,
    mapUuid: string,
    versions: string[] | null,
  ): Promise<void> {
    await this.sendJson(`/users/${enc(username)}/api-keys/${keyId}/scopes/${mapUuid}`, 'PUT', {
      versions,
    });
  }

  deleteApiKeyScope(username: string, keyId: string, mapUuid: string): Promise<void> {
    return this.del(`/users/${enc(username)}/api-keys/${keyId}/scopes/${mapUuid}`);
  }

  /** Removes every scope, leaving the key unscoped. */
  deleteAllApiKeyScopes(username: string, keyId: string): Promise<void> {
    return this.del(`/users/${enc(username)}/api-keys/${keyId}/scopes`);
  }

  // ---- tokens (tmd-kit's token routes) ------------------------------------

  /** The caller's own active MCP tokens. */
  async listMcpTokens(): Promise<TokenList<McpToken>> {
    const res = await this.getJson<KitTokenListWire<KitMcpTokenWire>>(MCP_TOKENS_PATH);
    return fromTokenListWire(res, fromMcpTokenWire);
  }

  /** `expiresAt` null: as long as the server allows. */
  async createMcpToken(input: {
    name: string;
    expiresAt: string | null;
    grants: McpTokenGrants;
  }): Promise<CreatedMcpToken> {
    const created = await this.sendJsonForJson<KitMcpTokenWire & { token: string }>(
      MCP_TOKENS_PATH,
      'POST',
      { name: input.name, expires_at: input.expiresAt, scopes: grantsToScopes(input.grants) },
    );
    return { ...fromMcpTokenWire(created), token: created.token };
  }

  deleteMcpToken(id: string): Promise<void> {
    return this.del(`${MCP_TOKENS_PATH}/${enc(id)}`);
  }

  /** The scopes an MCP token may be granted. */
  async listMcpScopes(): Promise<McpScope[]> {
    const res = await this.getJson<{ scopes: McpScope[] }>(`${MCP_TOKENS_PATH}/scopes`);
    return res.scopes;
  }

  /** The caller's own active API tokens. */
  listApiTokens(): Promise<TokenList<ApiToken>> {
    return this.listKitTokens(API_TOKENS_PATH);
  }

  createApiToken(input: ApiTokenInput): Promise<CreatedApiToken> {
    return this.createKitToken(API_TOKENS_PATH, input);
  }

  deleteApiToken(id: string): Promise<void> {
    return this.del(`${API_TOKENS_PATH}/${enc(id)}`);
  }

  /** The API tokens of the service account `name` (admin group only). Its
   * account is created on first use. */
  listServiceAccountTokens(name: string): Promise<TokenList<ApiToken>> {
    return this.listKitTokens(serviceAccountTokensPath(name));
  }

  createServiceAccountToken(name: string, input: ApiTokenInput): Promise<CreatedApiToken> {
    return this.createKitToken(serviceAccountTokensPath(name), input);
  }

  deleteServiceAccountToken(name: string, id: string): Promise<void> {
    return this.del(`${serviceAccountTokensPath(name)}/${enc(id)}`);
  }

  private async listKitTokens(path: string): Promise<TokenList<ApiToken>> {
    const res = await this.getJson<KitTokenListWire<KitTokenWire>>(path);
    return fromTokenListWire(res, fromTokenWire);
  }

  private async createKitToken(path: string, input: ApiTokenInput): Promise<CreatedApiToken> {
    const created = await this.sendJsonForJson<KitTokenWire & { token: string }>(path, 'POST', {
      name: input.name,
      expires_at: input.expiresAt,
    });
    return { ...fromTokenWire(created), token: created.token };
  }

  // ---- groups ------------------------------------------------------------

  /** GET /groups (admin-only): every group with what it grants. */
  listGroups(): Promise<Group[]> {
    return this.getJson('/groups');
  }

  /** GET /groups/directory (admins and map owners): every group's id and
   * name, for picking whom to share a map with. */
  listGroupDirectory(): Promise<DirectoryGroup[]> {
    return this.getJson('/groups/directory');
  }

  createGroup(input: GroupInput): Promise<Group> {
    return this.sendJsonForJson('/groups', 'POST', input);
  }

  async updateGroup(groupId: string, input: GroupInput): Promise<void> {
    await this.sendJson(`/groups/${enc(groupId)}`, 'PUT', input);
  }

  deleteGroup(groupId: string): Promise<void> {
    return this.del(`/groups/${enc(groupId)}`);
  }

  // ---- sync remotes ------------------------------------------------------

  listSyncRemotes(): Promise<SyncRemote[]> {
    return this.getJson('/sync/remotes');
  }

  createSyncRemote(input: SyncRemoteInput): Promise<SyncRemote> {
    return this.sendJsonForJson('/sync/remotes', 'POST', input);
  }

  async updateSyncRemote(remoteId: string, input: SyncRemoteInput): Promise<void> {
    await this.sendJson(`/sync/remotes/${remoteId}`, 'PUT', input);
  }

  deleteSyncRemote(remoteId: string): Promise<void> {
    return this.del(`/sync/remotes/${remoteId}`);
  }

  async triggerSyncRemote(remoteId: string): Promise<void> {
    await this.request(`/sync/remotes/${remoteId}/trigger`, { method: 'POST' });
  }

  listSyncRemoteLogs(remoteId: string): Promise<SyncLogEntry[]> {
    return this.getJson(`/sync/remotes/${remoteId}/logs`);
  }

  listRemoteMaps(remoteId: string): Promise<RemoteMap[]> {
    return this.getJson(`/sync/remotes/${remoteId}/remote-maps`);
  }

  listSelectedRemoteMaps(remoteId: string): Promise<string[]> {
    return this.getJson(`/sync/remotes/${remoteId}/selected-maps`);
  }

  // ---- audit log ---------------------------------------------------------

  listAuditLogs(query: AuditLogQuery): Promise<AuditLogEntry[]> {
    const params = new URLSearchParams();
    if (query.actor?.trim()) params.set('actor', query.actor.trim());
    if (query.action?.trim()) params.set('action', query.action.trim());
    if (query.entityType?.trim()) params.set('entityType', query.entityType.trim());
    if (query.entityId?.trim()) params.set('entityId', query.entityId.trim());
    params.set('limit', String(query.limit));
    params.set('offset', String(query.offset));
    return this.getJson('/audit-logs?' + params.toString());
  }
}
