import { createContext, useContext } from 'react';
import type { User } from '../../api/types';

export interface UsersData {
  users: User[];
  reloadUsers: () => Promise<void>;
}

export const UsersContext = createContext<UsersData | null>(null);

export function useUsers(): UsersData {
  const ctx = useContext(UsersContext);
  if (!ctx) throw new Error('useUsers must be used within UsersProvider');
  return ctx;
}
