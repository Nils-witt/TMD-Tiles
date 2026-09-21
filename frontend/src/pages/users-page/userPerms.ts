import type { AccountPermissions } from '../../api/types';

export const defaultCreatePerms: AccountPermissions = {
  canCreate: true,
  canEdit: true,
  canDelete: true,
  canEditGeoObjects: true,
  canDeleteGeoObjects: true,
  canViewAll: false,
  canViewAllVersions: false,
  isAdmin: false,
};
