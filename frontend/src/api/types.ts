// REST API response/request shapes, matching the Go handlers under
// internal/delivery/http/handler exactly (field names are JSON tags, not Go names).

import type { GeoJSON } from 'geojson';

export interface MapSummary {
  uuid: string;
  name: string;
  description: string;
  currentVersion: string;
  visibleToAll: boolean;
  anonymousAllowed: boolean;
  /** Whether the current version's geo objects are pushed to the address server. */
  addressSyncEnabled: boolean;
  owner: string;
  /** The sync remote this map is mirrored from; absent for a map that only lives on this server. */
  syncRemoteId?: string;
  /** The name of that sync remote. */
  syncRemoteName?: string;
  createdAt: string;
  createdBy: string;
  updatedAt: string;
  updatedBy: string;
  /** What the caller may do with this map. Only GET /maps and GET /maps/{id}
   * send it. */
  access?: MapAccess;
}

/** The caller's effective rights on one map (admins and the owner hold all). */
export interface MapAccess {
  /** Change the map's details and its version aliases. */
  canEdit: boolean;
  canDelete: boolean;
  /** Upload versions and change their GeoJSON layers. */
  canUploadVersion: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
  /** Manage the map's grants and transfer its ownership. */
  canManage: boolean;
}

/** A version's stored tile extent (see `MapBounds` for the center). */
export interface MapVersionBounds {
  minZoom: number;
  maxZoom: number;
  west: number;
  south: number;
  east: number;
  north: number;
}

export interface MapVersion {
  version: string;
  createdAt: string;
  createdBy: string;
  /** Absent until computed, or when the version has no tiles. */
  bounds?: MapVersionBounds;
}

/** One GeoJSON layer of a map version, without its data. */
export interface MapLayer {
  name: string;
  /** The `#rrggbb` color the layer is drawn in, or null when none was picked. */
  color: string | null;
  createdAt: string;
  createdBy: string;
  updatedAt: string;
  updatedBy: string;
}

/** A layer's GeoJSON document. */
export interface MapLayerContent {
  name: string;
  data: GeoJSON;
}

/** A layer ready to draw: its document and the color it is drawn in. */
export interface MapLayerData extends MapLayerContent {
  color: string;
}

export interface MapBounds {
  centerLng: number;
  centerLat: number;
  minZoom: number;
}

export interface User {
  username: string;
  canCreate: boolean;
  canEdit: boolean;
  canDelete: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
  canViewAll: boolean;
  canViewAllVersions: boolean;
  isAdmin: boolean;
  createdAt: string;
}

export interface Group {
  id: string;
  name: string;
  canCreate: boolean;
  canEdit: boolean;
  canDelete: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
  canViewAll: boolean;
  canViewAllVersions: boolean;
  isAdmin: boolean;
  oidcGroupClaim?: string;
  createdAt: string;
}

/** An entry of GET /users/directory: a username without permissions, for
 * picking whom to share a map with. */
export interface DirectoryUser {
  username: string;
}

/** An entry of GET /groups/directory: a group without what it grants. */
export interface DirectoryGroup {
  id: string;
  name: string;
}

export interface MapPermission {
  username: string;
  canView: boolean;
  canEdit: boolean;
  canDelete: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
  canViewAllVersions: boolean;
}

export interface MapGroupPermission {
  groupId: string;
  canView: boolean;
  canEdit: boolean;
  canDelete: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
  canViewAllVersions: boolean;
}

export interface MapAlias {
  alias: string;
  version: string;
  updatedAt: string;
  updatedBy: string;
}

export interface GeoObject {
  uuid: string;
  name: string;
  externalId?: string;
  latitude: number;
  longitude: number;
  street?: string;
  housenumber?: string;
  postcode?: string;
  city?: string;
  cityDistrict?: string;
  createdAt?: string;
  updatedAt?: string;
  /** Names of the geo object groups (see GeoObjectGroup) this object belongs to. */
  groups?: string[];
}

/** A named group geo objects of a map version may belong to (many groups per object). */
export interface GeoObjectGroup {
  name: string;
  /** The `#rrggbb` color geo objects of this group are drawn in, or null when none was picked. */
  color: string | null;
  createdAt: string;
  createdBy: string;
  updatedAt: string;
  updatedBy: string;
}

export interface ApiKey {
  id: string;
  name?: string;
  createdAt: string;
  createdBy: string;
  lastUsedAt?: string;
  scoped: boolean;
}

/** What tmd-kit's token routes say of every token, API or MCP. The token
 * itself is only ever returned once, on creation. */
export interface KitToken {
  id: string;
  name: string;
  /** The owner's OIDC subject, or "service:<name>" for a service account. */
  owner: string;
  ownerKind: string;
  /** Prefix and last characters, to tell tokens apart. */
  hint: string;
  createdAt: string;
  /** Absent: valid until revoked. */
  expiresAt?: string;
  lastUsedAt?: string;
}

/** A long-lived token for the MCP endpoint (/mcp), limited to its scopes. */
export interface McpToken extends KitToken {
  /** The scopes as granted, e.g. "maps:read" or "map:<uuid>". */
  scopes: string[];
  /** The scopes read as grants, for display. */
  grants: McpTokenGrants;
}

/** What an MCP token may do within one area. Write and delete each imply read. */
export interface McpTokenAccess {
  read: boolean;
  write: boolean;
  delete: boolean;
}

/** What an MCP token may do, never beyond its owner. Everything starts out off,
 * and can't be changed once the token exists. The server knows them as scopes
 * (see lib/mcpTokenGrants). */
export interface McpTokenGrants {
  maps: McpTokenAccess;
  layers: McpTokenAccess;
  geoObjects: McpTokenAccess;
  /** Creating maps, and copying them together with read access to maps. */
  createMaps: boolean;
  /** Every map the owner can see; `mapIds` is then empty. */
  allMaps: boolean;
  /** The maps the token reaches when `allMaps` is off. Maps the token creates or
   * copies are added by the server. */
  mapIds: string[];
}

export interface CreatedMcpToken extends McpToken {
  token: string;
}

/** A scope MCP tokens may be granted, as the server describes it. */
export interface McpScope {
  name: string;
  description: string;
}

/** A long-lived bearer token for the REST API that acts as its owner, with the
 * owner's current permissions, except on admin routes and token management. */
export type ApiToken = KitToken;

export interface CreatedApiToken extends ApiToken {
  token: string;
}

/** The caller's tokens, and what applies to a new one. */
export interface TokenList<T> {
  tokens: T[];
  /** How long a new token may be valid; null without a limit. */
  maxLifetimeSeconds: number | null;
  /** The sign-in at the provider is too long ago to create a token. */
  loginRequired: boolean;
}

/** What creating an API token takes; `expiresAt` null: as long as the server
 * allows. */
export interface ApiTokenInput {
  name: string;
  expiresAt: string | null;
}

export interface GeneratedKeyPair {
  publicKeyPem: string;
  privateKeyPem: string;
}

export interface ApiKeyScope {
  mapUuid: string;
  versions?: string[];
}

export interface SyncRemote {
  id: string;
  name: string;
  baseUrl: string;
  pollIntervalSec: number;
  enabled: boolean;
  syncAllMaps: boolean;
  syncNewMaps: boolean;
  syncGeoObjects: boolean;
  lastSyncAt?: string;
  lastSyncStatus?: string;
  lastSyncError?: string;
}

export interface SyncLogEntry {
  time: string;
  level: string;
  message: string;
}

export interface RemoteMap {
  uuid: string;
  name: string;
}

export interface AuditLogEntry {
  occurredAt: string;
  actor: string;
  action: string;
  entityType: string;
  entityId: string;
  detail: string;
}

export interface CurrentPermissions {
  /** The account the server resolved the caller to, as map owners and user
   * rows name it. It can differ from the provider's preferred_username. */
  username: string;
  canCreate: boolean;
  isAdmin: boolean;
}

export interface VersionInfo {
  version?: string;
  commit: string;
  instanceName?: string;
  /** This server's own persistent identifier, stable across restarts. */
  serverUuid?: string;
  /** Whether an address server is configured, for address autocompletion and
   * the per-map address sync switch. */
  addressServerAvailable?: boolean;
}

/** Outcome of a map's last push to the address server. */
export interface AddressSyncState {
  lastSyncAt: string;
  status: 'ok' | 'error';
  /** The error, or which geo objects were skipped. */
  message: string;
  synced: number;
  /** Geo objects whose street the address server doesn't know. */
  skipped: number;
}

/** A map as GET /maps/{id} returns it. */
export interface MapDetail extends MapSummary {
  /** Absent until the map has been pushed to the address server. */
  addressSync?: AddressSyncState;
}

/** An address server search result: a street, with one of its house numbers
 * when it has any. */
export interface Address {
  streetId: string;
  houseNumberId?: string;
  street: string;
  houseNumber?: number;
  numberAddition?: string;
  postcode?: string;
  city: string;
  district: string;
  country: string;
  latitude: number;
  longitude: number;
}

/** An address found by a reverse lookup, with how far it lies from the
 * looked-up point. */
export interface NearbyAddress extends Address {
  distanceMeters: number;
}

/** GET /ui-config: the OpenID provider and public client the UI signs in
 * with. */
export interface UIConfig {
  oidc: {
    issuer: string;
    clientId: string;
    /** Space-separated. */
    scope: string;
  };
}

// ---- request payloads ------------------------------------------------------

export interface MapInput {
  name: string;
  description: string;
  currentVersion: string;
  visibleToAll: boolean;
  anonymousAllowed: boolean;
  /** Only applied on update; omitted keeps the stored value. */
  addressSyncEnabled?: boolean;
}

/** Per-map access flags granted to a user or a group. */
export interface MapGrant {
  canView: boolean;
  canEdit: boolean;
  canDelete: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
  canViewAllVersions: boolean;
}

/** Global permission flags carried by a user or a group. */
export interface AccountPermissions {
  canCreate: boolean;
  canEdit: boolean;
  canDelete: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
  canViewAll: boolean;
  canViewAllVersions: boolean;
  isAdmin: boolean;
}

export interface GroupInput extends AccountPermissions {
  name: string;
  oidcGroupClaim: string;
}

export interface SyncRemoteInput {
  name: string;
  baseUrl: string;
  pollIntervalSec: number;
  enabled: boolean;
  syncAllMaps: boolean;
  syncNewMaps: boolean;
  syncGeoObjects: boolean;
  selectedMapUuids?: string[];
}

export interface AuditLogQuery {
  actor?: string;
  action?: string;
  entityType?: string;
  entityId?: string;
  limit: number;
  offset: number;
}

/** One message pushed over the realtime WebSocket (GET /ws). A `change` names
 * the entity that changed by identifiers only; the data itself is refetched
 * through the normal endpoints. A `resync` means events may have been missed. */
export interface RealtimeMessage {
  type: 'change' | 'resync';
  /** Audit-log entity type, e.g. `map`, `geo_object`, `user`. */
  entity?: string;
  action?: string;
  id?: string;
  mapId?: string;
  version?: string;
}
