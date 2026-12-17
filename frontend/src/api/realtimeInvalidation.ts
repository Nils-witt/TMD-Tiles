// Turns realtime change notices into react-query invalidations. A notice says
// which entity changed, never its data, so the cache is marked stale and the
// queries currently on screen refetch through the normal, permission-checked
// endpoints.

import type { QueryClient, QueryKey } from '@tanstack/react-query';
import { queryKeys } from './queryKeys';
import type { RealtimeMessage } from './types';

const { under } = queryKeys;

/** Notices arriving within this window are merged into one round of refetches
 * (a sync or a bulk edit can produce a burst). */
const BATCH_MS = 100;

/** What a message invalidates: a list of key prefixes, or every query. */
export type Invalidation = QueryKey[] | 'all';

/** The query-key prefixes affected by `message`. Anything this doesn't
 * recognise invalidates everything: refetching too much is harmless, showing
 * stale data is not. */
export function invalidationsFor(message: RealtimeMessage): Invalidation {
  if (message.type === 'resync') return 'all';

  const { entity, mapId, version } = message;

  // Everything about one map. Without a map id (shouldn't happen) fall back
  // to all map data.
  const map: QueryKey = mapId ? under.map(mapId) : under.allMaps;

  switch (entity) {
    case 'map':
    case 'map_version':
    case 'map_owner':
      return [queryKeys.maps, map];
    case 'geo_object':
      if (!mapId) return [under.allMaps];
      return [version ? queryKeys.geoObjects(mapId, version) : under.mapGeoObjects(mapId)];
    case 'map_version_layer':
      if (!mapId) return [under.allMaps];
      return [version ? queryKeys.mapLayers(mapId, version) : under.mapLayers(mapId)];
    case 'geo_object_group':
      if (!mapId) return [under.allMaps];
      return [
        version ? queryKeys.geoObjectGroups(mapId, version) : under.mapGeoObjectGroups(mapId),
      ];
    case 'map_alias':
      return [mapId ? queryKeys.mapAliases(mapId) : under.allMaps];
    case 'map_permission':
    case 'group_map_permission':
      // The map list and everything about the map: a grant decides which maps
      // the affected user sees and, through flags such as
      // can_view_all_versions, which versions and details of this one.
      return [queryKeys.maps, map];
    case 'user':
      // Global flags also decide what the user may do with each map (its `access`).
      return [under.users, queryKeys.currentPermissions, queryKeys.maps];
    case 'api_key':
    case 'api_key_scope':
      return [under.users, queryKeys.currentPermissions];
    case 'group':
      return [under.groups, under.users, queryKeys.currentPermissions, queryKeys.maps];
    case 'mcp_token':
      return [queryKeys.mcpTokens];
    case 'api_token':
      return [under.apiTokens];
    case 'sync_remote':
      return [under.sync];
    case 'audit_log':
      return [under.auditLogs];
    default:
      return 'all';
  }
}

export interface RealtimeInvalidator {
  /** Queues the invalidations for `message`. */
  handle: (message: RealtimeMessage) => void;
  /** Queues an invalidation of every query. */
  invalidateAll: () => void;
  /** Drops anything still queued. */
  dispose: () => void;
}

export function createRealtimeInvalidator(queryClient: QueryClient): RealtimeInvalidator {
  let pending = new Map<string, QueryKey>();
  let everything = false;
  let timer: ReturnType<typeof setTimeout> | null = null;

  const flush = () => {
    timer = null;
    const keys = pending;
    const all = everything;
    pending = new Map();
    everything = false;

    if (all) {
      void queryClient.invalidateQueries();
      return;
    }
    for (const queryKey of keys.values()) void queryClient.invalidateQueries({ queryKey });
  };

  const schedule = () => {
    timer ??= setTimeout(flush, BATCH_MS);
  };

  return {
    handle: (message) => {
      const invalidation = invalidationsFor(message);
      if (invalidation === 'all') {
        everything = true;
      } else {
        for (const key of invalidation) pending.set(JSON.stringify(key), key);
      }
      schedule();
    },
    invalidateAll: () => {
      everything = true;
      schedule();
    },
    dispose: () => {
      if (timer !== null) clearTimeout(timer);
      timer = null;
      pending.clear();
      everything = false;
    },
  };
}
