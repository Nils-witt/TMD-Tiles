import { createContext, useContext } from 'react';
import type { MapSummary } from '../../api/types';

export interface MapsData {
  maps: MapSummary[];
  reloadMaps: () => Promise<void>;
  mapName: (uuid: string) => string;
}

export const MapsContext = createContext<MapsData | null>(null);

export function useMaps(): MapsData {
  const ctx = useContext(MapsContext);
  if (!ctx) throw new Error('useMaps must be used within MapsProvider');
  return ctx;
}
