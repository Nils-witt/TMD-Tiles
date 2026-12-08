// The app is served under /ui by the Go server. The router is declared from
// these segments (App.tsx) and every link and redirect uses the paths built
// from them, so a path can't drift between the two.
export const ROUTE_SEGMENTS = {
  base: 'ui',
  login: 'login',
  callback: 'callback',
  maps: 'maps',
  users: 'users',
  groups: 'groups',
  sync: 'sync',
  audit: 'audit',
  mcpTokens: 'mcp-tokens',
  apiTokens: 'api-tokens',
} as const;

const BASE = `/${ROUTE_SEGMENTS.base}`;

export const ROUTES = {
  root: BASE,
  login: `${BASE}/${ROUTE_SEGMENTS.login}`,
  callback: `${BASE}/${ROUTE_SEGMENTS.callback}`,
  maps: `${BASE}/${ROUTE_SEGMENTS.maps}`,
  map: (mapUuid: string) => `${BASE}/${ROUTE_SEGMENTS.maps}/${mapUuid}`,
  users: `${BASE}/${ROUTE_SEGMENTS.users}`,
  groups: `${BASE}/${ROUTE_SEGMENTS.groups}`,
  sync: `${BASE}/${ROUTE_SEGMENTS.sync}`,
  audit: `${BASE}/${ROUTE_SEGMENTS.audit}`,
  mcpTokens: `${BASE}/${ROUTE_SEGMENTS.mcpTokens}`,
  apiTokens: `${BASE}/${ROUTE_SEGMENTS.apiTokens}`,
} as const;
