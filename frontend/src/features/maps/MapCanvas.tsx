import { useEffect, useRef, useState } from 'react';
import type { Map as MapLibreMap, Marker } from 'maplibre-gl';
import { Box } from '@mui/material';
import { useApi } from '../../api/useApi';
import ErrorBanner from '../../components/ErrorBanner';
import './MapCanvas.scss';

export interface MapFocus {
  latitude: number;
  longitude: number;
}

export interface MapView extends MapFocus {
  zoom: number;
}

/** Shows (or, when `focus` is null, hides) the focus marker and centers the map on it. */
function applyFocus(
  instance: MapLibreMap | undefined,
  marker: Marker | undefined,
  focus: MapFocus | null | undefined,
  animate: boolean,
) {
  if (!instance || !marker) return;
  if (!focus) {
    marker.remove();
    return;
  }
  const center: [number, number] = [focus.longitude, focus.latitude];
  marker.setLngLat(center).addTo(instance);
  if (animate) instance.flyTo({ center });
  else instance.jumpTo({ center });
}

/** MapLibre canvas showing the raster tiles of one map version. Fills its
 * parent (flex: 1), so the parent must give it a height.
 *
 * `onClick` reports the position the user clicked. `initialLatitude` /
 * `initialLongitude` center the map when it is created.
 *
 * `focus` centers the map on a position and shows a marker there; pass a new
 * object to re-center on the same position.
 *
 * `initialView` overrides the default view (the map's bounds) when the map is
 * created; `onViewChange` reports the view whenever the user stops moving it. */
export default function MapCanvas({
  mapUuid,
  version,
  initialLatitude,
  initialLongitude,
  focus,
  onClick,
  initialView,
  onViewChange,
}: {
  mapUuid: string;
  version: string;
  initialLatitude?: number;
  initialLongitude?: number;
  focus?: MapFocus | null;
  onClick?: (latitude: number, longitude: number) => void;
  initialView?: MapView;
  onViewChange?: (view: MapView) => void;
}) {
  const api = useApi();
  const containerRef = useRef<HTMLDivElement | null>(null);
  // Read at init time only, so typing in a surrounding form doesn't rebuild the map.
  const [error, setError] = useState<string | null>(null);
  const initialRef = useRef({ initialLatitude, initialLongitude });
  const focusRef = useRef(focus);
  const mapRef = useRef<MapLibreMap | undefined>(undefined);
  const focusMarkerRef = useRef<Marker | undefined>(undefined);
  const onClickRef = useRef(onClick);
  const initialViewRef = useRef(initialView);
  const onViewChangeRef = useRef(onViewChange);
  useEffect(() => {
    initialRef.current = { initialLatitude, initialLongitude };
    focusRef.current = focus;
    onClickRef.current = onClick;
    initialViewRef.current = initialView;
    onViewChangeRef.current = onViewChange;
  });

  useEffect(() => {
    const node = containerRef.current;
    if (!node) return;

    let cancelled = false;
    let instance: MapLibreMap | undefined;

    void (async () => {
      // maplibre-gl is a large dependency (~500 kB) only needed once a map is
      // actually shown, so it's loaded on demand alongside the bounds fetch
      // rather than bundled into the main chunk.
      const [maplibregl, bounds] = await Promise.all([
        import('maplibre-gl').then(async (mod) => {
          await import('maplibre-gl/dist/maplibre-gl.css');
          return mod;
        }),
        api.getMapBounds(mapUuid, version).catch(() => null),
      ]);
      if (cancelled) return;

      let center: [number, number] = [0, 0];
      let zoom = 1;
      if (bounds) {
        center = [bounds.centerLng, bounds.centerLat];
        zoom = bounds.minZoom;
      }
      const { initialLatitude: lat, initialLongitude: lng } = initialRef.current;
      const hasInitial = lat != null && lng != null;
      if (hasInitial) center = [lng, lat];
      const view = initialViewRef.current;
      if (view) {
        center = [view.longitude, view.latitude];
        zoom = view.zoom;
      }

      instance = new maplibregl.Map({
        container: node,
        // The session token goes in a header, not the tile URL, so it stays
        // out of access logs and Referer headers.
        transformRequest: (url) => api.authorizeTileRequest(url),
        style: {
          version: 8,
          sources: {
            tiles: {
              type: 'raster',
              tiles: [api.mapTileUrl(mapUuid, version)],
              tileSize: 256,
            },
          },
          layers: [{ id: 'tiles', type: 'raster', source: 'tiles' }],
        },
        center,
        zoom,
      });
      instance.addControl(new maplibregl.NavigationControl());
      mapRef.current = instance;
      const focusMarker = new maplibregl.Marker();
      focusMarkerRef.current = focusMarker;
      applyFocus(instance, focusMarker, focusRef.current, false);
      instance.on('click', (e) => {
        if (onClickRef.current) onClickRef.current(e.lngLat.lat, e.lngLat.lng);
      });
      instance.on('moveend', () => {
        const c = instance?.getCenter();
        if (!c || !instance) return;
        onViewChangeRef.current?.({
          latitude: c.lat,
          longitude: c.lng,
          zoom: instance.getZoom(),
        });
      });
      // 404s are normal for tiles outside the tileset's coverage; only an
      // auth failure means the map will stay blank.
      instance.on('error', (e) => {
        const status = (e.error as { status?: number } | undefined)?.status;
        if (status === 401 || status === 403) {
          setError('Not authorized to load map tiles. Your session may have expired.');
        }
      });
    })().catch((err) => {
      if (!cancelled) setError(err instanceof Error ? err.message : 'Could not load the map.');
    });

    return () => {
      cancelled = true;
      instance?.remove();
      mapRef.current = undefined;
      focusMarkerRef.current = undefined;
    };
  }, [api, mapUuid, version]);

  useEffect(() => {
    applyFocus(mapRef.current, focusMarkerRef.current, focus, true);
  }, [focus]);

  return (
    <>
      <ErrorBanner message={error} />
      <Box ref={containerRef} className="map-canvas" />
    </>
  );
}
