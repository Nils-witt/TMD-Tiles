import { describe, expect, it } from 'vitest';
import { queryKeys } from './queryKeys';
import { invalidationsFor } from './realtimeInvalidation';

describe('invalidationsFor', () => {
  it('refetches everything on a resync and on unknown entities', () => {
    expect(invalidationsFor({ type: 'resync' })).toBe('all');
    expect(invalidationsFor({ type: 'change', entity: 'something_new' })).toBe('all');
  });

  it("limits a geo object change to its version's geo objects", () => {
    expect(
      invalidationsFor({ type: 'change', entity: 'geo_object', mapId: 'm1', version: 'v2' }),
    ).toEqual([queryKeys.geoObjects('m1', 'v2')]);
  });

  it.each(['map_permission', 'group_map_permission'] as const)(
    'refreshes the map list and the whole map when a %s grant changes',
    (entity) => {
      expect(invalidationsFor({ type: 'change', entity, mapId: 'm1' })).toEqual([
        queryKeys.maps,
        queryKeys.under.map('m1'),
      ]);
    },
  );

  it("refreshes the user's own permissions when a group changes", () => {
    const keys = invalidationsFor({ type: 'change', entity: 'group' });
    expect(keys).toContainEqual(queryKeys.currentPermissions);
  });

  it('refetches the map list, whose access a user or group change can alter', () => {
    for (const entity of ['user', 'group'] as const) {
      expect(invalidationsFor({ type: 'change', entity })).toContainEqual(queryKeys.maps);
    }
  });
});
