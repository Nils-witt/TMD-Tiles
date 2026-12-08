import type { AccountPermissions } from '../api/types';

/** Accessible names for the permission flags shown as checkboxes in the users
 * and groups tables (the column headers are abbreviated; a screen reader
 * needs the full meaning plus whose row it is). */
export const PERM_LABELS: Record<keyof AccountPermissions, string> = {
  canCreate: 'Create maps',
  canEdit: 'Edit maps',
  canDelete: 'Delete maps',
  canEditGeoObjects: 'Edit geo objects',
  canDeleteGeoObjects: 'Delete geo objects',
  canViewAll: 'View all maps',
  canViewAllVersions: 'View all versions',
  isAdmin: 'Administrator',
};

/** How the permission flags are grouped wherever they're edited. */
export const PERM_GROUPS: { title: string; keys: (keyof AccountPermissions)[] }[] = [
  { title: 'Maps', keys: ['canCreate', 'canEdit', 'canDelete'] },
  { title: 'Geo objects', keys: ['canEditGeoObjects', 'canDeleteGeoObjects'] },
  { title: 'Visibility', keys: ['canViewAll', 'canViewAllVersions'] },
  { title: 'Administration', keys: ['isAdmin'] },
];

/** Just the permission flags, so nothing else on a user or group is sent back on save. */
export function pickPerms(a: AccountPermissions): AccountPermissions {
  return {
    canCreate: a.canCreate,
    canEdit: a.canEdit,
    canDelete: a.canDelete,
    canEditGeoObjects: a.canEditGeoObjects,
    canDeleteGeoObjects: a.canDeleteGeoObjects,
    canViewAll: a.canViewAll,
    canViewAllVersions: a.canViewAllVersions,
    isAdmin: a.isAdmin,
  };
}
