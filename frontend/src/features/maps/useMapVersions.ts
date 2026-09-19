import { createContext, useContext } from 'react';
import type { MapVersion } from '../../api/types';

export interface MapVersionsData {
  versions: MapVersion[];
  error: string | null;
  reloadVersions: () => Promise<void>;
}

export const MapVersionsContext = createContext<MapVersionsData | null>(null);

export function useMapVersions(): MapVersionsData {
  const ctx = useContext(MapVersionsContext);
  if (!ctx) throw new Error('useMapVersions must be used within MapVersionsProvider');
  return ctx;
}
