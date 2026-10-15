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
