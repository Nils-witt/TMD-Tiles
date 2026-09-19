import { createContext, useContext } from 'react';

export interface CurrentPermissionsData {
  isAdmin: boolean;
}

export const CurrentPermissionsContext = createContext<CurrentPermissionsData | null>(null);

export function useCurrentPermissions(): CurrentPermissionsData {
  const ctx = useContext(CurrentPermissionsContext);
  if (!ctx) throw new Error('useCurrentPermissions must be used within CurrentPermissionsProvider');
  return ctx;
}
