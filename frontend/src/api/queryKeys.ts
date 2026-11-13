// Every query key in one place, so what is cached (and cleared on logout) is
// visible at a glance and two hooks can't collide on a key by accident.
export const queryKeys = {
  currentPermissions: ['permissions', 'me'] as const,
  serverPublicKey: ['server', 'public-key'] as const,
  version: ['server', 'version'] as const,

  addressSearch: (q: string) => ['address-search', q] as const,

  maps: ['maps', 'list'] as const,
  mapDetail: (mapUuid: string) => ['maps', mapUuid, 'detail'] as const,
  // A map's current version is part of the key: uploading or promoting a
  // version changes which versions exist, so that must not serve the old list.
  mapVersions: (mapUuid: string, currentVersion: string | null) =>
    ['maps', mapUuid, 'versions', currentVersion] as const,
  geoObjects: (mapUuid: string, version: string) =>
    ['maps', mapUuid, 'geo-objects', version] as const,
  mapLayers: (mapUuid: string, version: string) => ['maps', mapUuid, 'layers', version] as const,
  mapLayer: (mapUuid: string, version: string, name: string) =>
    ['maps', mapUuid, 'layers', version, name] as const,
  geoObjectGroups: (mapUuid: string, version: string) =>
    ['maps', mapUuid, 'geo-object-groups', version] as const,
  mapAliases: (mapUuid: string) => ['maps', mapUuid, 'aliases'] as const,
  mapPermissions: (mapUuid: string) => ['maps', mapUuid, 'permissions'] as const,
  mapGroupPermissions: (mapUuid: string) => ['maps', mapUuid, 'group-permissions'] as const,

  users: ['users', 'list'] as const,
  userDirectory: ['users', 'directory'] as const,
  localUsernames: ['users', 'local'] as const,
  apiKeys: (username: string) => ['users', username, 'api-keys'] as const,
  apiKeyScopes: (username: string, keyId: string) =>
    ['users', username, 'api-keys', keyId, 'scopes'] as const,

  groups: ['groups', 'list'] as const,
  groupDirectory: ['groups', 'directory'] as const,

  mcpTokens: ['mcp-tokens'] as const,

  // Both under one prefix, so a realtime notice refreshes whichever is shown.
  apiTokens: ['api-tokens', 'mine'] as const,
  userApiTokens: (username: string) => ['api-tokens', 'user', username] as const,

  syncRemotes: ['sync', 'remotes'] as const,
  syncRemoteMaps: (remoteId: string) => ['sync', 'remotes', remoteId, 'maps'] as const,
  syncLog: (remoteId: string) => ['sync', 'remotes', remoteId, 'log'] as const,

  auditLogs: (filter: unknown) => ['audit-logs', filter] as const,

  // Prefixes covering many keys at once, for invalidating a whole family (a
  // realtime notice says "something about this map changed", not which query).
  under: {
    allMaps: ['maps'] as const,
    map: (mapUuid: string) => ['maps', mapUuid] as const,
    mapGeoObjects: (mapUuid: string) => ['maps', mapUuid, 'geo-objects'] as const,
    mapLayers: (mapUuid: string) => ['maps', mapUuid, 'layers'] as const,
    mapGeoObjectGroups: (mapUuid: string) => ['maps', mapUuid, 'geo-object-groups'] as const,
    users: ['users'] as const,
    groups: ['groups'] as const,
    sync: ['sync'] as const,
    auditLogs: ['audit-logs'] as const,
    apiTokens: ['api-tokens'] as const,
  },
};
