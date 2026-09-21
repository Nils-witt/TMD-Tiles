/** Accessible names for the permission flags shown as checkboxes in the users
 * and groups tables (the column headers are abbreviated; a screen reader
 * needs the full meaning plus whose row it is). */
export const PERM_LABELS = {
  canCreate: 'Create maps',
  canEdit: 'Edit maps',
  canDelete: 'Delete maps',
  canEditGeoObjects: 'Edit geo objects',
  canDeleteGeoObjects: 'Delete geo objects',
  canViewAll: 'View all maps',
  canViewAllVersions: 'View all versions',
  isAdmin: 'Administrator',
} as const;
