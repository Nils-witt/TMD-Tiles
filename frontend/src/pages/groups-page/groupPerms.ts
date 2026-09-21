import type { AccountPermissions } from '../../api/types';

export const defaultPerms: AccountPermissions = {
  canCreate: false,
  canEdit: false,
  canDelete: false,
  canEditGeoObjects: false,
  canDeleteGeoObjects: false,
  canViewAll: false,
  canViewAllVersions: false,
  isAdmin: false,
};
