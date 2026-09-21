export interface GroupPermState {
  canCreate: boolean;
  canEdit: boolean;
  canDelete: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
  canViewAll: boolean;
  canViewAllVersions: boolean;
  isAdmin: boolean;
}

export const defaultPerms: GroupPermState = {
  canCreate: false,
  canEdit: false,
  canDelete: false,
  canEditGeoObjects: false,
  canDeleteGeoObjects: false,
  canViewAll: false,
  canViewAllVersions: false,
  isAdmin: false,
};
