import { createContext, useContext } from 'react';
import type { Group } from '../../api/types';

export interface GroupsData {
  groups: Group[];
  reloadGroups: () => Promise<void>;
  groupName: (id: string) => string;
}

export const GroupsContext = createContext<GroupsData | null>(null);

export function useGroups(): GroupsData {
  const ctx = useContext(GroupsContext);
  if (!ctx) throw new Error('useGroups must be used within GroupsProvider');
  return ctx;
}
