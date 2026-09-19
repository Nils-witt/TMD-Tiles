import { createContext, useContext } from 'react';
import type { SyncRemote } from '../../api/types';

export interface SyncRemotesData {
  remotes: SyncRemote[];
  error: string | null;
  reloadRemotes: () => Promise<void>;
}

export const SyncRemotesContext = createContext<SyncRemotesData | null>(null);

export function useSyncRemotes(): SyncRemotesData {
  const ctx = useContext(SyncRemotesContext);
  if (!ctx) throw new Error('useSyncRemotes must be used within SyncRemotesProvider');
  return ctx;
}
