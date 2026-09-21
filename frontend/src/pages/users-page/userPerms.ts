export interface UserPermState {
  canCreate: boolean;
  canEdit: boolean;
  canDelete: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
  canViewAll: boolean;
  canViewAllVersions: boolean;
  isAdmin: boolean;
}

export const defaultCreatePerms: UserPermState = {
  canCreate: true,
  canEdit: true,
  canDelete: true,
  canEditGeoObjects: true,
  canDeleteGeoObjects: true,
  canViewAll: false,
  canViewAllVersions: false,
  isAdmin: false,
};
