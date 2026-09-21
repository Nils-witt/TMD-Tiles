import type { GeoObject } from '../../api/types';

export type GeoObjectSortKey = 'name' | 'street' | 'createdAt' | 'updatedAt';
export type SortDirection = 'asc' | 'desc';

export const GEO_OBJECT_SORT_OPTIONS: { key: GeoObjectSortKey; label: string }[] = [
  { key: 'name', label: 'Name' },
  { key: 'street', label: 'Street' },
  { key: 'createdAt', label: 'Created' },
  { key: 'updatedAt', label: 'Updated' },
];

// Case-insensitive, and "Object 2" sorts before "Object 10".
const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' });

function timestamp(value: string | undefined): number {
  return value ? Date.parse(value) : NaN;
}

function hasValue(o: GeoObject, key: GeoObjectSortKey): boolean {
  switch (key) {
    case 'name':
      return true;
    case 'street':
      return Boolean(o.street);
    case 'createdAt':
    case 'updatedAt':
      return !Number.isNaN(timestamp(o[key]));
  }
}

// Only called when both objects have a value for the key.
function compareByKey(a: GeoObject, b: GeoObject, key: GeoObjectSortKey): number {
  switch (key) {
    case 'name':
      return collator.compare(a.name, b.name);
    case 'street':
      return (
        collator.compare(a.street ?? '', b.street ?? '') ||
        collator.compare(a.housenumber ?? '', b.housenumber ?? '')
      );
    case 'createdAt':
    case 'updatedAt':
      return timestamp(a[key]) - timestamp(b[key]);
  }
}

export function sortGeoObjects(
  objects: GeoObject[],
  key: GeoObjectSortKey,
  direction: SortDirection,
): GeoObject[] {
  const sign = direction === 'asc' ? 1 : -1;
  return [...objects].sort((a, b) => {
    // Objects without a value (no street, no timestamp) stay last in either direction.
    const hasA = hasValue(a, key);
    const hasB = hasValue(b, key);
    if (hasA !== hasB) return hasA ? -1 : 1;
    const primary = hasA ? compareByKey(a, b, key) * sign : 0;
    // Ties fall back to name ascending so the order is stable.
    return primary || collator.compare(a.name, b.name);
  });
}
