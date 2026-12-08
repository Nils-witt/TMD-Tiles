import { describe, expect, it } from 'vitest';
import type { McpTokenGrants } from '../api/types';
import {
  grantsAnything,
  grantsToScopes,
  NO_GRANTS,
  scopesToGrants,
  withAccess,
} from './mcpTokenGrants';

const NONE = { read: false, write: false, delete: false };

describe('withAccess', () => {
  it('turns read on with write or delete', () => {
    expect(withAccess(NONE, 'write', true)).toEqual({ read: true, write: true, delete: false });
    expect(withAccess(NONE, 'delete', true)).toEqual({ read: true, write: false, delete: true });
  });

  it('turns write and delete off with read', () => {
    expect(withAccess({ read: true, write: true, delete: true }, 'read', false)).toEqual(NONE);
  });

  it('keeps read when write is turned off', () => {
    expect(withAccess({ read: true, write: true, delete: false }, 'write', false)).toEqual({
      read: true,
      write: false,
      delete: false,
    });
  });
});

describe('scopes', () => {
  const grants: McpTokenGrants = {
    maps: { read: true, write: false, delete: false },
    layers: { read: true, write: true, delete: false },
    geoObjects: { read: true, write: true, delete: true },
    createMaps: true,
    allMaps: false,
    mapIds: ['m1', 'm2'],
  };

  it('sends read only where nothing implies it', () => {
    expect(grantsToScopes(grants)).toEqual([
      'maps:read',
      'layers:write',
      'geo-objects:write',
      'geo-objects:delete',
      'maps:create',
      'map:m1',
      'map:m2',
    ]);
  });

  it('reads back the grants it sent', () => {
    expect(scopesToGrants(grantsToScopes(grants))).toEqual(grants);
  });

  it('sends maps:* instead of single maps for all maps', () => {
    expect(grantsToScopes({ ...NO_GRANTS, allMaps: true, mapIds: ['m1'] })).toEqual(['maps:*']);
  });

  it('ignores scopes it does not know', () => {
    expect(scopesToGrants(['users:read'])).toEqual(NO_GRANTS);
  });
});

describe('grantsAnything', () => {
  it('is false for a new token and true once anything is granted', () => {
    expect(grantsAnything(NO_GRANTS)).toBe(false);
    expect(grantsAnything({ ...NO_GRANTS, createMaps: true })).toBe(true);
    expect(grantsAnything({ ...NO_GRANTS, layers: { ...NONE, read: true } })).toBe(true);
  });
});
