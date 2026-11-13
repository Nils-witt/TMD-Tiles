import { createContext } from 'react';
import type {
  GeoObject,
  GeoObjectGroup,
  MapLayer,
  MapLayerData,
  MapSummary,
  MapVersion,
} from '../api/types.ts';
import type { GeoObjectImportItem } from '../features/maps/geoObjectsCsv.ts';
import type { GeoObjectGroupFilter } from '../features/maps/geoObjectSort.ts';
import type { LayerDraftControls } from '../features/maps/useLayerDraft.ts';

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
  /** Group membership the geo-object list is filtered by; empty groups + `ungrouped`
   * false matches everything. Combined (AND) with `geoObjectFilter`. */
  geoObjectGroupFilter: GeoObjectGroupFilter;
  setGeoObjectGroupFilter: (filter: GeoObjectGroupFilter) => void;
  /** `geoObjects` narrowed down by `geoObjectFilter` and `geoObjectGroupFilter`. */
  filteredGeoObjects: GeoObject[];
  /** Whether the (filtered) geo objects are drawn on the map, not just the selected one. */
  showGeoObjectsOnMap: boolean;
  setShowGeoObjectsOnMap: (show: boolean) => void;
  /** Ids of the selected geo objects, in the order they were selected (the last
   * one is the map's focus). Only ids of existing objects in the selected version. */
  selectedGeoObjects: string[];
  /** Replaces the selection; an empty list clears it. */
  setSelectedGeoObjects: (geoObjectIds: string[]) => void;
  /** Adds the geo object to the selection, or removes it when already selected. */
  toggleSelectedGeoObject: (geoObjectId: string) => void;
  /** Creates (no `uuid`) or updates a geo object, then reloads the list.
   * Rejects with the API error so the caller can show it. */
  saveGeoObject: (geoObject: Partial<GeoObject>) => Promise<void>;
  /** Deletes geo objects, drops them from the selection and reloads
   * the list. Rejects with the API error (also on partial failure, after the
   * reload) so the caller can show it. */
  deleteGeoObjects: (geoObjectIds: string[]) => Promise<void>;
  /** Applies `patch` on top of each geo object's current data, then reloads the
   * list. Rejects like `deleteGeoObjects` on (partial) failure. */
  patchGeoObjects: (geoObjectIds: string[], patch: Partial<GeoObject>) => Promise<void>;
  /** Creates or updates one geo object per item (see `GeoObjectImportItem`), then
   * reloads the list. Rejects like `deleteGeoObjects` on (partial) failure. */
  importGeoObjects: (items: GeoObjectImportItem[]) => Promise<void>;
  /** Adds groupName to each geo object's existing group membership (objects
   * already in it are left alone), then reloads the list. Rejects like
   * `deleteGeoObjects` on (partial) failure. */
  addGeoObjectsToGroup: (geoObjectIds: string[], groupName: string) => Promise<void>;
  /** Replaces each geo object's address with the address server's address
   * nearest to its position, then reloads the list. Resolves with the number of
   * objects left alone because no address was found near them. Rejects like
   * `deleteGeoObjects` on (partial) failure. */
  lookUpGeoObjectAddresses: (geoObjectIds: string[]) => Promise<number>;
  /** The geo object groups of the selected version, by name. */
  geoObjectGroups: GeoObjectGroup[];
  /** The color each geo object group is drawn in, by name: the one saved
   * with the group, else one from the palette by the group's place in the list. */
  geoObjectGroupColors: Record<string, string>;
  /** The color the geo object group `name` has, or would get if it were added now. */
  suggestGeoObjectGroupColor: (name: string) => string;
  /** Creates the geo object group, or updates its color if it exists (without
   * one, a replaced group keeps its color and a new one has none), then
   * reloads the list. Rejects with the API error so the caller can show it. */
  saveGeoObjectGroup: (name: string, color?: string) => Promise<void>;
  /** Sets an existing geo object group's color on the server, then reloads
   * the list. Rejects with the API error so the caller can show it. */
  setGeoObjectGroupColor: (name: string, color: string) => Promise<void>;
  /** Deletes the geo object group (its geo objects are only ungrouped, not
   * deleted), then reloads the list and the geo objects. Rejects with the
   * API error so the caller can show it. */
  deleteGeoObjectGroup: (name: string) => Promise<void>;
  /** The GeoJSON layers of the selected version, by name. */
  layers: MapLayer[];
  /** Names of the layers drawn on the map. Only names of existing layers in the selected version. */
  visibleLayers: string[];
  /** Shows the layer on the map, or hides it when it is already shown. */
  toggleLayerVisible: (name: string) => void;
  /** The color each layer is drawn in, by layer name: the one saved with the
   * layer, else one from the palette by the layer's place in the list. */
  layerColors: Record<string, string>;
  /** Sets the color (`#rrggbb`) of a layer on the server, then reloads the
   * layers. Rejects with the API error so the caller can show it. */
  setLayerColor: (name: string, color: string) => Promise<void>;
  /** The color the layer `name` has, or would get if it were added now. */
  suggestLayerColor: (name: string) => string;
  /** The GeoJSON of every visible layer that has loaded, ready for the map. */
  layerData: MapLayerData[];
  /** Creates the layer or replaces its GeoJSON (`geoJson` is the document as text)
   * and shows it on the map. `color` is the layer's new color; without it a
   * replaced layer keeps its color. Rejects with the API error so the caller
   * can show it. */
  saveLayer: (name: string, geoJson: string, color?: string) => Promise<void>;
  /** Deletes the layer. Rejects with the API error so the caller can show it. */
  deleteLayer: (name: string) => Promise<void>;
  /** The layer being drawn or edited on the map, and how to change it. Changes
   * only exist in the browser until `saveLayerDraft` saves them. */
  layerDraft: LayerDraftControls;
  /** Loads the layer's current GeoJSON into `layerDraft` for editing. Rejects
   * with the API error so the caller can show it. */
  editLayer: (name: string) => Promise<void>;
  /** Saves the drawing (a shape in progress is completed first) as the layer
   * `name`, shows it on the map and ends the drawing. `color` is the layer's
   * new color; without it an existing layer keeps its color. Rejects with the
   * API error, keeping the drawing, so the caller can show it. */
  saveLayerDraft: (name: string, color?: string) => Promise<void>;
  reloadVersions: () => void;
  /** Last load error for the versions, geo-object or layer lists, or a visible layer's data, if any. */
  error: string | null;
}

export const MapContext = createContext<MapData | null>(null);
