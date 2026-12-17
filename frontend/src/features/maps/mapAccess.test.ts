import { describe, expect, it } from 'vitest';
import type { MapAccess, MapSummary } from '../../api/types.ts';
import { mapAccess } from './mapAccess.ts';

const ALL: MapAccess = {
  canEdit: true,
  canDelete: true,
  canUploadVersion: true,
  canEditGeoObjects: true,
  canDeleteGeoObjects: true,
  canManage: true,
};

function map(extra: Partial<MapSummary>): MapSummary {
  return {
    uuid: 'm',
    name: 'm',
    description: '',
    currentVersion: '1',
    visibleToAll: false,
    anonymousAllowed: false,
    addressSyncEnabled: false,
    owner: 'alice',
    createdAt: '',
    createdBy: 'alice',
    updatedAt: '',
    updatedBy: 'alice',
    ...extra,
  };
}

describe('mapAccess', () => {
  it('passes on what the server reports', () => {
    const access = { ...ALL, canDelete: false, canManage: false };
    expect(mapAccess(map({ access }))).toEqual(access);
  });

  it('offers nothing without access or without a map', () => {
    expect(Object.values(mapAccess(map({})))).not.toContain(true);
    expect(Object.values(mapAccess(null))).not.toContain(true);
  });

  it('leaves only managing a synced map', () => {
    expect(mapAccess(map({ access: ALL, syncRemoteId: 'r' }))).toEqual({
      canEdit: false,
      canDelete: false,
      canUploadVersion: false,
      canEditGeoObjects: false,
      canDeleteGeoObjects: false,
      canManage: true,
    });
  });
});
