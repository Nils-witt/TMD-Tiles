import { createContext, useContext } from 'react';
import type { GeoObject } from '../../api/types';

export interface GeoObjectsData {
  versions: string[];
  version: string;
  setVersion: (v: string) => void;
  objects: GeoObject[];
  selected: Set<string>;
  error: string | null;
  toggleSelect: (id: string) => void;
  toggleSelectAll: (checked: boolean) => void;
  saveObject: (id: string, payload: Partial<GeoObject>) => Promise<void>;
  createObject: (payload: Partial<GeoObject>) => Promise<void>;
  deleteObject: (id: string) => Promise<void>;
  deleteSelected: () => Promise<void>;
}

export const GeoObjectsContext = createContext<GeoObjectsData | null>(null);

export function useGeoObjects(): GeoObjectsData {
  const ctx = useContext(GeoObjectsContext);
  if (!ctx) throw new Error('useGeoObjects must be used within GeoObjectsProvider');
  return ctx;
}
