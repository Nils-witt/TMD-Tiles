import type { MaterialSymbol } from 'material-symbols';

// Every icon the UI shows. scripts/subset-icon-font.mjs reads this list and
// keeps only these icons in the font, so an icon missing here renders as its
// name: SymbolIcon's `name` only accepts these.
export const ICON_NAMES = [
  'add',
  'add_location_alt',
  'check',
  'close',
  'content_copy',
  'delete',
  'download',
  'draw',
  'edit',
  'edit_road',
  'filter_alt',
  'group_add',
  'layers',
  'location_on',
  'login',
  'menu',
  'more_vert',
  'near_me',
  'pentagon',
  'save',
  'sort',
  'sync',
  'timeline',
  'translate',
  'travel_explore',
  'undo',
  'upload_file',
  'view_list',
  'visibility',
  'visibility_off',
  'vpn_key_off',
  'workspaces',
] as const satisfies readonly MaterialSymbol[];

export type IconName = (typeof ICON_NAMES)[number];
