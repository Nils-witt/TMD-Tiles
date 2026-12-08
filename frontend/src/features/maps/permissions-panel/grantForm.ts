export interface GrantFormState {
  canView: boolean;
  canViewAllVersions: boolean;
  canEdit: boolean;
  canDelete: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
}

const GRANT_KEYS: (keyof GrantFormState)[] = [
  'canView',
  'canViewAllVersions',
  'canEdit',
  'canDelete',
  'canEditGeoObjects',
  'canDeleteGeoObjects',
];

const GRANT_LABELS: Record<keyof GrantFormState, string> = {
  canView: 'Can view',
  canViewAllVersions: 'Can view all versions',
  canEdit: 'Can edit',
  canDelete: 'Can delete',
  canEditGeoObjects: 'Can edit geo objects',
  canDeleteGeoObjects: 'Can delete geo objects',
};

const GRANT_CHIPS: Record<keyof GrantFormState, string> = {
  canView: 'View',
  canViewAllVersions: 'All versions',
  canEdit: 'Edit',
  canDelete: 'Delete',
  canEditGeoObjects: 'Geo edit',
  canDeleteGeoObjects: 'Geo delete',
};

/** The flags of a grant, in display order: `label` for the checkbox that sets
 * it, `chip` for the short form shown in a list of grants. */
export const GRANT_FIELDS: { key: keyof GrantFormState; label: string; chip: string }[] =
  GRANT_KEYS.map((key) => ({ key, label: GRANT_LABELS[key], chip: GRANT_CHIPS[key] }));

/** Just the grant's flags, without whatever else the object carries (who
 * holds it, when it was granted...). */
export function pickGrant(g: GrantFormState): GrantFormState {
  return {
    canView: g.canView,
    canViewAllVersions: g.canViewAllVersions,
    canEdit: g.canEdit,
    canDelete: g.canDelete,
    canEditGeoObjects: g.canEditGeoObjects,
    canDeleteGeoObjects: g.canDeleteGeoObjects,
  };
}

/** Whether two grants carry the same flags. */
export function sameGrant(a: GrantFormState, b: GrantFormState): boolean {
  return GRANT_KEYS.every((key) => a[key] === b[key]);
}

export const defaultGrant: GrantFormState = {
  canView: true,
  canViewAllVersions: false,
  canEdit: false,
  canDelete: false,
  canEditGeoObjects: false,
  canDeleteGeoObjects: false,
};
