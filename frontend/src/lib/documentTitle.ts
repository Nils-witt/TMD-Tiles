import { ROUTES } from '../routes';

// The tab title is "<page> - <application> - TMD" in every TMD UI, so tabs of
// the different services can be told apart.
const APPLICATION = 'Tiles';

const PAGE_NAMES: Readonly<Record<string, string>> = {
  [ROUTES.login]: 'Login',
  [ROUTES.callback]: 'Login',
  [ROUTES.maps]: 'Maps',
  [ROUTES.users]: 'Users',
  [ROUTES.groups]: 'Groups',
  [ROUTES.sync]: 'Sync',
  [ROUTES.audit]: 'Audit log',
  [ROUTES.mcpTokens]: 'MCP tokens',
  [ROUTES.apiTokens]: 'API tokens',
};

const MAP_PATH = new RegExp(`^${ROUTES.maps}/[^/]+$`);

/** documentTitle is the browser tab title for a path; a path without a page
 * of its own gets "Tiles - TMD". */
export function documentTitle(pathname: string): string {
  const path = pathname.replace(/\/+$/, '');
  const page = PAGE_NAMES[path] ?? (MAP_PATH.test(path) ? 'Map' : undefined);
  return [page, APPLICATION, 'TMD'].filter(Boolean).join(' - ');
}
