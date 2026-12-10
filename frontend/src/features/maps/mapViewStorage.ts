import type { MapView } from './MapCanvas';

// The old product name stays in the key, so saved views survive the rename.
const keyFor = (mapUuid: string) => `tileserve:map-view:${mapUuid}`;

/** Last saved viewpoint of a map, or undefined if none (or it is unreadable). */
export function loadMapView(mapUuid: string): MapView | undefined {
  try {
    const raw = localStorage.getItem(keyFor(mapUuid));
    if (!raw) return undefined;
    const v = JSON.parse(raw) as Partial<MapView>;
    if (
      typeof v.latitude === 'number' &&
      typeof v.longitude === 'number' &&
      typeof v.zoom === 'number' &&
      Number.isFinite(v.latitude) &&
      Number.isFinite(v.longitude) &&
      Number.isFinite(v.zoom)
    ) {
      return { latitude: v.latitude, longitude: v.longitude, zoom: v.zoom };
    }
  } catch {
    // Storage unavailable or corrupt entry: fall back to the default view.
  }
  return undefined;
}

export function saveMapView(mapUuid: string, view: MapView) {
  try {
    localStorage.setItem(keyFor(mapUuid), JSON.stringify(view));
  } catch {
    // Storage unavailable or full: the view just won't be restored.
  }
}
