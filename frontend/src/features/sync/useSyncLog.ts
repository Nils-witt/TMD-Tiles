import { createContext, useContext } from 'react';
import type { SyncLogEntry } from '../../api/types';

export interface SyncLogData {
  entries: SyncLogEntry[];
  error: string | null;
  reloadLog: () => Promise<void>;
}

export const SyncLogContext = createContext<SyncLogData | null>(null);

export function useSyncLog(): SyncLogData {
  const ctx = useContext(SyncLogContext);
  if (!ctx) throw new Error('useSyncLog must be used within SyncLogProvider');
  return ctx;
}
