import { useEffect, useRef } from 'react';
import type { Map as MapLibreMap } from 'maplibre-gl';
import { Box } from '@mui/material';
import { useApi } from '../../api/ApiContext';

/** MapLibre canvas showing the raster tiles of one map version. Fills its
 * parent (flex: 1), so the parent must give it a height.
 *
 * When `onPick` is set, clicking the map or dragging the marker reports the
 * chosen position; a marker is shown at `initialLatitude`/`initialLongitude`
 * if both are given. */
export default function MapCanvas({
  mapUuid,
  version,
  onPick,
  initialLatitude,
  initialLongitude,
}: {
  mapUuid: string;
  version: string;
  onPick?: (latitude: number, longitude: number) => void;
  initialLatitude?: number;
  initialLongitude?: number;
}) {
  const api = useApi();
  const containerRef = useRef<HTMLDivElement | null>(null);
  // Read at init time only, so typing in a surrounding form doesn't rebuild the map.
  const onPickRef = useRef(onPick);
  const initialRef = useRef({ initialLatitude, initialLongitude });
  useEffect(() => {
    onPickRef.current = onPick;
    initialRef.current = { initialLatitude, initialLongitude };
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

      if (onPickRef.current) {
        const marker = new maplibregl.Marker({ draggable: true }).setLngLat(center);
        if (hasInitial) marker.addTo(instance);
        marker.on('dragend', () => {
          const pos = marker.getLngLat();
          onPickRef.current?.(pos.lat, pos.lng);
        });
        instance.on('click', (e) => {
          marker.setLngLat(e.lngLat).addTo(instance!);
          onPickRef.current?.(e.lngLat.lat, e.lngLat.lng);
        });
      }
    })();

    return () => {
      cancelled = true;
      instance?.remove();
    };
  }, [api, mapUuid, version]);

  return <Box ref={containerRef} sx={{ flex: 1, minHeight: 0, width: '100%' }} />;
}
