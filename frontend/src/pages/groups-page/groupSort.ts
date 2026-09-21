import type { Group } from '../../api/types';
import { sortBy, type SortDirection } from '../../lib/sort';

export type GroupSortKey = 'name' | 'createdAt';

export function sortGroups(groups: Group[], key: GroupSortKey, direction: SortDirection): Group[] {
  return sortBy(
    groups,
    direction,
    (g) => (key === 'name' ? g.name : Date.parse(g.createdAt)),
    (g) => g.name,
  );
}

/** Matches the name and both directory links, since admins look groups up by either. */
export function filterGroups(groups: Group[], search: string): Group[] {
  const needle = search.trim().toLowerCase();
  if (!needle) return groups;
  return groups.filter((g) =>
    [g.name, g.ldapGroupDn, g.oidcGroupClaim].some((v) => v?.toLowerCase().includes(needle)),
  );
}
