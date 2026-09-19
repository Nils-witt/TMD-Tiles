import { createContext, useContext } from 'react';
import type { MapPermission } from '../../api/types';

export interface MapPermissionsData {
  grants: MapPermission[];
  error: string | null;
  reloadPermissions: () => Promise<void>;
}

export const MapPermissionsContext = createContext<MapPermissionsData | null>(null);

export function useMapPermissions(): MapPermissionsData {
  const ctx = useContext(MapPermissionsContext);
  if (!ctx) throw new Error('useMapPermissions must be used within MapPermissionsProvider');
  return ctx;
}
