import { createContext, useContext } from 'react';
import type { MapGroupPermission } from '../../api/types';

export interface MapGroupPermissionsData {
  groupGrants: MapGroupPermission[];
  error: string | null;
  reloadGroupPermissions: () => Promise<void>;
}

export const MapGroupPermissionsContext = createContext<MapGroupPermissionsData | null>(null);

export function useMapGroupPermissions(): MapGroupPermissionsData {
  const ctx = useContext(MapGroupPermissionsContext);
  if (!ctx)
    throw new Error('useMapGroupPermissions must be used within MapGroupPermissionsProvider');
  return ctx;
}
