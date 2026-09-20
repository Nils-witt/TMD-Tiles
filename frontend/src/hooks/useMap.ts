import { useContext } from 'react';
import { MapContext, type MapData } from '../contexts/MapContext.ts';

export function useMap(): MapData {
  const ctx = useContext(MapContext);
  if (!ctx) throw new Error('useMap must be used within MapProvider');
  return ctx;
}
