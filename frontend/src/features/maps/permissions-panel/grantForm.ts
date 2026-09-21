export interface GrantFormState {
  canView: boolean;
  canViewAllVersions: boolean;
  canEdit: boolean;
  canDelete: boolean;
  canEditGeoObjects: boolean;
  canDeleteGeoObjects: boolean;
}

/** The flags of a grant, in display order: `label` for the checkbox that sets
 * it, `chip` for the short form shown in a list of grants. */
export const GRANT_FIELDS: { key: keyof GrantFormState; label: string; chip: string }[] = [
  { key: 'canView', label: 'Can view', chip: 'View' },
  { key: 'canViewAllVersions', label: 'Can view all versions', chip: 'All versions' },
  { key: 'canEdit', label: 'Can edit', chip: 'Edit' },
  { key: 'canDelete', label: 'Can delete', chip: 'Delete' },
  { key: 'canEditGeoObjects', label: 'Can edit geo objects', chip: 'Geo edit' },
  { key: 'canDeleteGeoObjects', label: 'Can delete geo objects', chip: 'Geo delete' },
];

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
  return GRANT_FIELDS.every(({ key }) => a[key] === b[key]);
}

export const defaultGrant: GrantFormState = {
  canView: true,
  canViewAllVersions: false,
  canEdit: false,
  canDelete: false,
  canEditGeoObjects: false,
  canDeleteGeoObjects: false,
};
