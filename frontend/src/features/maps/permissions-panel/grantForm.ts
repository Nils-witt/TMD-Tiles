import type { TFunction } from 'i18next';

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

/** The flags of a grant, in display order: `label` for the checkbox that sets
 * it, `chip` for the short form shown in a list of grants. */
export function grantFields(
  t: TFunction,
): { key: keyof GrantFormState; label: string; chip: string }[] {
  return GRANT_KEYS.map((key) => ({
    key,
    label: t(`permissionsPanel.fields.${key}`),
    chip: t(`permissionsPanel.chips.${key}`),
  }));
}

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
