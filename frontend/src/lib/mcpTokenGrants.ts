import type { TFunction } from 'i18next';
import type { McpTokenAccess, McpTokenGrants } from '../api/types';

/** The areas an MCP token is granted access to, in display order. */
export const MCP_AREAS = ['maps', 'layers', 'geoObjects'] as const;
export type McpArea = (typeof MCP_AREAS)[number];

/** The kinds of access to an area, in display order. */
export const MCP_ACCESS_KINDS = ['read', 'write', 'delete'] as const;
export type McpAccessKind = (typeof MCP_ACCESS_KINDS)[number];

const NO_ACCESS: McpTokenAccess = { read: false, write: false, delete: false };

/** A new token's grants: nothing at all, until the user ticks something. */
export const NO_GRANTS: McpTokenGrants = {
  maps: NO_ACCESS,
  layers: NO_ACCESS,
  geoObjects: NO_ACCESS,
  createMaps: false,
  allMaps: false,
  mapIds: [],
};

/** `access` with `kind` turned on or off, keeping the server's rule that write
 * and delete each imply read: turning either on turns read on, and turning read
 * off turns both off. */
export function withAccess(
  access: McpTokenAccess,
  kind: McpAccessKind,
  on: boolean,
): McpTokenAccess {
  if (kind === 'read') return on ? { ...access, read: true } : NO_ACCESS;
  return { ...access, [kind]: on, read: access.read || on };
}

/** The scope prefix of an area, as the server names it. */
const AREA_SCOPES: Record<McpArea, string> = {
  maps: 'maps',
  layers: 'layers',
  geoObjects: 'geo-objects',
};

const CREATE_MAPS_SCOPE = 'maps:create';
const ALL_MAPS_SCOPE = 'maps:*';
const MAP_SCOPE_PREFIX = 'map:';

/** The scopes the server grants for `grants`: write and delete stand for read
 * as well, so read is only sent on its own. */
export function grantsToScopes(grants: McpTokenGrants): string[] {
  const scopes: string[] = [];
  for (const area of MCP_AREAS) {
    const access = grants[area];
    if (access.read && !access.write && !access.delete) scopes.push(`${AREA_SCOPES[area]}:read`);
    if (access.write) scopes.push(`${AREA_SCOPES[area]}:write`);
    if (access.delete) scopes.push(`${AREA_SCOPES[area]}:delete`);
  }
  if (grants.createMaps) scopes.push(CREATE_MAPS_SCOPE);
  if (grants.allMaps) scopes.push(ALL_MAPS_SCOPE);
  else for (const id of grants.mapIds) scopes.push(MAP_SCOPE_PREFIX + id);
  return scopes;
}

/** Reads the server's scopes back as grants, ignoring any it doesn't know. */
export function scopesToGrants(scopes: readonly string[]): McpTokenGrants {
  const held = new Set(scopes);
  const access = (area: McpArea): McpTokenAccess => {
    const write = held.has(`${AREA_SCOPES[area]}:write`);
    const del = held.has(`${AREA_SCOPES[area]}:delete`);
    return { read: held.has(`${AREA_SCOPES[area]}:read`) || write || del, write, delete: del };
  };
  return {
    maps: access('maps'),
    layers: access('layers'),
    geoObjects: access('geoObjects'),
    createMaps: held.has(CREATE_MAPS_SCOPE),
    allMaps: held.has(ALL_MAPS_SCOPE),
    mapIds: scopes
      .filter((s) => s.startsWith(MAP_SCOPE_PREFIX))
      .map((s) => s.slice(MAP_SCOPE_PREFIX.length)),
  };
}

/** Whether `grants` allow anything at all. */
export function grantsAnything(grants: McpTokenGrants): boolean {
  return grants.createMaps || MCP_AREAS.some((area) => grants[area].read);
}

/** Display names of the areas. */
export function areaLabels(t: TFunction): Record<McpArea, string> {
  return {
    maps: t('mcpTokens.areas.maps'),
    layers: t('mcpTokens.areas.layers'),
    geoObjects: t('mcpTokens.areas.geoObjects'),
  };
}

/** Display names of the kinds of access. */
export function accessLabels(t: TFunction): Record<McpAccessKind, string> {
  return {
    read: t('mcpTokens.access.read'),
    write: t('mcpTokens.access.write'),
    delete: t('mcpTokens.access.delete'),
  };
}
