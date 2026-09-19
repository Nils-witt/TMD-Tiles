import { useEffect, useRef } from 'react';
import type { Map as MapLibreMap, Marker } from 'maplibre-gl';
import { Box } from '@mui/material';
import { useApi } from '../../api/useApi';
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
 * When `onPick` is set, clicking the map or dragging the marker reports the
 * chosen position; a marker is shown at `initialLatitude`/`initialLongitude`
 * if both are given.
 *
 * `focus` centers the map on a position and shows a marker there; pass a new
 * object to re-center on the same position. While `onFocusMove` is set, that
 * marker becomes draggable and clicking the map moves it, reporting the new
 * position without re-centering the map.
 *
 * `initialView` overrides the default view (the map's bounds) when the map is
 * created; `onViewChange` reports the view whenever the user stops moving it. */
export default function MapCanvas({
  mapUuid,
  version,
  onPick,
  initialLatitude,
  initialLongitude,
  focus,
  onFocusMove,
  onClick,
  initialView,
  onViewChange,
}: {
  mapUuid: string;
  version: string;
  onPick?: (latitude: number, longitude: number) => void;
  initialLatitude?: number;
  initialLongitude?: number;
  focus?: MapFocus | null;
  onFocusMove?: (latitude: number, longitude: number) => void;
  onClick?: (latitude: number, longitude: number) => void;
  initialView?: MapView;
  onViewChange?: (view: MapView) => void;
}) {
  const api = useApi();
  const containerRef = useRef<HTMLDivElement | null>(null);
  // Read at init time only, so typing in a surrounding form doesn't rebuild the map.
  const onPickRef = useRef(onPick);
  const initialRef = useRef({ initialLatitude, initialLongitude });
  const focusRef = useRef(focus);
  const onFocusMoveRef = useRef(onFocusMove);
  const mapRef = useRef<MapLibreMap | undefined>(undefined);
  const focusMarkerRef = useRef<Marker | undefined>(undefined);
  const onClickRef = useRef(onClick);
  const initialViewRef = useRef(initialView);
  const onViewChangeRef = useRef(onViewChange);
  useEffect(() => {
    onPickRef.current = onPick;
    initialRef.current = { initialLatitude, initialLongitude };
    focusRef.current = focus;
    onFocusMoveRef.current = onFocusMove;
    onClickRef.current = onClick;
    initialViewRef.current = initialView;
    onViewChangeRef.current = onViewChange;
  });

  useEffect(() => {
    const node = containerRef.current;
    if (!node) return;

    let cancelled = false;
    let instance: MapLibreMap | undefined;

    (async () => {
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
      const focusMarker = new maplibregl.Marker({ draggable: !!onFocusMoveRef.current });
      focusMarkerRef.current = focusMarker;
      applyFocus(instance, focusMarker, focusRef.current, false);
      focusMarker.on('dragend', () => {
        const pos = focusMarker.getLngLat();
        onFocusMoveRef.current?.(pos.lat, pos.lng);
      });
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

      if (onPickRef.current) {
        const marker = new maplibregl.Marker({ draggable: true }).setLngLat(center);
        if (hasInitial) marker.addTo(instance);
        marker.on('dragend', () => {
          const pos = marker.getLngLat();
          onPickRef.current?.(pos.lat, pos.lng);
        });
        instance.on('click', (e) => {
          if (onClickRef.current) onClickRef.current(e.lngLat.lat, e.lngLat.lng);
        });
      }
    })();

    return () => {
      cancelled = true;
      instance?.remove();
      mapRef.current = undefined;
      focusMarkerRef.current = undefined;
      onClickRef.current = undefined;
    };
  }, [api, mapUuid, version]);

  useEffect(() => {
    applyFocus(mapRef.current, focusMarkerRef.current, focus, true);
  }, [focus]);

  const movable = !!onFocusMove;
  useEffect(() => {
    focusMarkerRef.current?.setDraggable(movable);
  }, [movable]);

  return <Box ref={containerRef} className="map-canvas" />;
}
