import type { TFunction } from 'i18next';
import type { GeoObject } from '../../api/types';
import { naturalCollator as collator, type SortDirection } from '../../lib/sort';

export type GeoObjectSortKey = 'name' | 'street' | 'createdAt' | 'updatedAt';

export function geoObjectSortOptions(t: TFunction): { key: GeoObjectSortKey; label: string }[] {
  return [
    { key: 'name', label: t('mapsList.columns.name') },
    { key: 'street', label: t('geoObjectDialog.streetLabel') },
    { key: 'createdAt', label: t('mapsList.columns.created') },
    { key: 'updatedAt', label: t('mapsList.columns.updated') },
  ];
}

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

export interface GeoObjectGroupFilter {
  /** Names of groups an object may belong to (OR'd together). */
  groups: string[];
  /** Also match objects that belong to no group at all. */
  ungrouped: boolean;
}

export const NO_GEO_OBJECT_GROUP_FILTER: GeoObjectGroupFilter = { groups: [], ungrouped: false };

export function isGeoObjectGroupFilterActive(filter: GeoObjectGroupFilter): boolean {
  return filter.groups.length > 0 || filter.ungrouped;
}

function matchesGroupFilter(o: GeoObject, filter: GeoObjectGroupFilter): boolean {
  const groups = o.groups ?? [];
  if (groups.length === 0) return filter.ungrouped;
  return filter.groups.some((g) => groups.includes(g));
}

/** `objects` narrowed by name (matched against `search`) and by group
 * membership (`groupFilter`); both conditions must hold (AND), while
 * multiple selected groups match on any (OR). An inactive `groupFilter`
 * (see `isGeoObjectGroupFilterActive`) matches everything. */
export function filterGeoObjects(
  objects: GeoObject[],
  search: string,
  groupFilter: GeoObjectGroupFilter,
): GeoObject[] {
  const term = search.trim().toLowerCase();
  const byName = term ? objects.filter((o) => o.name.toLowerCase().includes(term)) : objects;
  return isGeoObjectGroupFilterActive(groupFilter)
    ? byName.filter((o) => matchesGroupFilter(o, groupFilter))
    : byName;
}
