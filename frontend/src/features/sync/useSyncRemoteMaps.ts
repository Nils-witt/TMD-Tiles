import { createContext, useContext } from 'react';
import type { RemoteMap } from '../../api/types';

export interface SyncRemoteMapsData {
  remoteMaps: RemoteMap[];
  selectedMapUuids: string[];
  error: string | null;
}

export const SyncRemoteMapsContext = createContext<SyncRemoteMapsData | null>(null);

export function useSyncRemoteMaps(): SyncRemoteMapsData {
  const ctx = useContext(SyncRemoteMapsContext);
  if (!ctx) throw new Error('useSyncRemoteMaps must be used within SyncRemoteMapsProvider');
  return ctx;
}
