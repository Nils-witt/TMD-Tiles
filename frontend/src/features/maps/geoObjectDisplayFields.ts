import type { TFunction } from 'i18next';
import type { GeoObject } from '../../api/types';
import { fmtDate } from '../../lib/format';

/** Pieces of a geo object that can optionally show up under its name in the sidebar list. */
export type GeoObjectDisplayField =
  'address' | 'coordinates' | 'externalId' | 'cityDistrict' | 'groups' | 'createdAt' | 'updatedAt';

const FIELD_LABEL_KEYS: Record<GeoObjectDisplayField, string> = {
  address: 'geoObjectsSidebar.displayFields.address',
  coordinates: 'geoObjectsSidebar.displayFields.coordinates',
  externalId: 'geoObjectDialog.externalIdLabel',
  cityDistrict: 'geoObjectDialog.cityDistrictLabel',
  groups: 'geoObjectDialog.groupsLabel',
  createdAt: 'mapsList.columns.created',
  updatedAt: 'mapsList.columns.updated',
};

const FIELD_KEYS = Object.keys(FIELD_LABEL_KEYS) as GeoObjectDisplayField[];

export const DEFAULT_GEO_OBJECT_DISPLAY_FIELDS: GeoObjectDisplayField[] = [
  'address',
  'coordinates',
];

export function geoObjectDisplayFieldOptions(
  t: TFunction,
): { key: GeoObjectDisplayField; label: string }[] {
  return FIELD_KEYS.map((key) => ({ key, label: t(FIELD_LABEL_KEYS[key]) }));
}

function addressLine(o: GeoObject): string {
  const street = [o.street, o.housenumber].filter(Boolean).join(' ');
  const city = [o.postcode, o.city].filter(Boolean).join(' ');
  return [street, city].filter(Boolean).join(', ');
}

/** The value of one display field for `o`, or '' when it has nothing to show
 * (an empty field is left out of the list rather than shown blank). */
function fieldValue(o: GeoObject, field: GeoObjectDisplayField): string {
  switch (field) {
    case 'address':
      return addressLine(o);
    case 'coordinates':
      return `${o.latitude.toFixed(6)}, ${o.longitude.toFixed(6)}`;
    case 'externalId':
      return o.externalId ?? '';
    case 'cityDistrict':
      return o.cityDistrict ?? '';
    case 'groups':
      return (o.groups ?? []).join(', ');
    case 'createdAt':
      return o.createdAt ? fmtDate(o.createdAt) : '';
    case 'updatedAt':
      return o.updatedAt ? fmtDate(o.updatedAt) : '';
  }
}

/** The non-empty lines to show under `o`'s name, in `fields` order. */
export function geoObjectDisplayLines(o: GeoObject, fields: GeoObjectDisplayField[]): string[] {
  return fields.map((f) => fieldValue(o, f)).filter((v) => v !== '');
}

const STORAGE_KEY = 'tileserve:geo-objects-display-fields';

/** The user's chosen display fields, or the default when nothing was saved yet
 * or the saved value can't be read. An intentionally empty selection (the user
 * unchecked everything) is preserved as empty, not treated as "unset". */
export function loadGeoObjectDisplayFields(): GeoObjectDisplayField[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT_GEO_OBJECT_DISPLAY_FIELDS;
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return DEFAULT_GEO_OBJECT_DISPLAY_FIELDS;
    const valid = new Set<string>(FIELD_KEYS);
    return parsed.filter((v): v is GeoObjectDisplayField => typeof v === 'string' && valid.has(v));
  } catch {
    return DEFAULT_GEO_OBJECT_DISPLAY_FIELDS;
  }
}

export function saveGeoObjectDisplayFields(fields: GeoObjectDisplayField[]) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(fields));
  } catch {
    // Storage unavailable or full: the preference just won't be persisted.
  }
}
