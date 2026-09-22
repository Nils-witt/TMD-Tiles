import type { TFunction } from 'i18next';
import type { AccountPermissions } from '../api/types';

/** Accessible names for the permission flags shown as checkboxes in the users
 * and groups tables (the column headers are abbreviated; a screen reader
 * needs the full meaning plus whose row it is). */
export function permLabels(t: TFunction): Record<keyof AccountPermissions, string> {
  return {
    canCreate: t('permissions.labels.canCreate'),
    canEdit: t('permissions.labels.canEdit'),
    canDelete: t('permissions.labels.canDelete'),
    canEditGeoObjects: t('permissions.labels.canEditGeoObjects'),
    canDeleteGeoObjects: t('permissions.labels.canDeleteGeoObjects'),
    canViewAll: t('permissions.labels.canViewAll'),
    canViewAllVersions: t('permissions.labels.canViewAllVersions'),
    isAdmin: t('permissions.labels.isAdmin'),
  };
}

/** How the permission flags are grouped wherever they're edited. */
export function permGroups(t: TFunction): { title: string; keys: (keyof AccountPermissions)[] }[] {
  return [
    { title: t('permissions.groups.maps'), keys: ['canCreate', 'canEdit', 'canDelete'] },
    {
      title: t('permissions.groups.geoObjects'),
      keys: ['canEditGeoObjects', 'canDeleteGeoObjects'],
    },
    { title: t('permissions.groups.visibility'), keys: ['canViewAll', 'canViewAllVersions'] },
    { title: t('permissions.groups.administration'), keys: ['isAdmin'] },
  ];
}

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
