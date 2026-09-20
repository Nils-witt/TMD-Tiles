import { createContext, useContext } from 'react';
import type { GeoObject, MapSummary, MapVersion } from '../../api/types.ts';
import type { GeoObjectImportItem } from './geoObjectsCsv.ts';

export interface MapData {
  uuid: string | null;
  map?: MapSummary;
  /** True while the maps list is still loading, i.e. `map` may just not be here yet. */
  loading: boolean;
  versions: MapVersion[];
  /** The version the user picked, else the map's current version. */
  selectedVersion: MapVersion | null;
  setSelectedVersion: (version: MapVersion | null) => void;
  geoObjects: GeoObject[];
  /** Text the geo-object list is filtered by (matched against the name). */
  geoObjectFilter: string;
  setGeoObjectFilter: (filter: string) => void;
  /** `geoObjects` narrowed down by `geoObjectFilter`. */
  filteredGeoObjects: GeoObject[];
  selectedGeoObject: string | null;
  setSelectedGeoObject: (geoObjectId: string | null) => void;
  /** Creates (no `uuid`) or updates a geo object, then reloads the list.
   * Rejects with the API error so the caller can show it. */
  saveGeoObject: (geoObject: Partial<GeoObject>) => Promise<void>;
  /** Deletes geo objects, clears the map selection if it was deleted and reloads
   * the list. Rejects with the API error (also on partial failure, after the
   * reload) so the caller can show it. */
  deleteGeoObjects: (geoObjectIds: string[]) => Promise<void>;
  /** Applies `patch` on top of each geo object's current data, then reloads the
   * list. Rejects like `deleteGeoObjects` on (partial) failure. */
  patchGeoObjects: (geoObjectIds: string[], patch: Partial<GeoObject>) => Promise<void>;
  /** Creates or updates one geo object per item (see `GeoObjectImportItem`), then
   * reloads the list. Rejects like `deleteGeoObjects` on (partial) failure. */
  importGeoObjects: (items: GeoObjectImportItem[]) => Promise<void>;
  reloadVersions: () => void;
  /** Last load error for the versions or geo-object list, if any. */
  error: string | null;
}

export const MapContext = createContext<MapData | null>(null);

export function useMap(): MapData {
  const ctx = useContext(MapContext);
  if (!ctx) throw new Error('useMap must be used within MapProvider');
  return ctx;
}
