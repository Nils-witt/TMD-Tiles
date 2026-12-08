import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { GeoJSON } from 'geojson';
import type { GeoJSONSource, Map as MapLibreMap, Marker, RasterTileSource } from 'maplibre-gl';
import { Box } from '@mui/material';
import type { MapLayerData } from '../../api/types';
import { useApi } from '../../hooks/useApi';
import { useAuth } from '../../hooks/useAuth';
import ErrorBanner from '../../components/ErrorBanner';
import './MapCanvas.scss';

export interface MapFocus {
  latitude: number;
  longitude: number;
}

export interface MapPoint extends MapFocus {
  id: string;
}

/** A handle the user can drag, for editing a shape: a `vertex` moves, a
 * `midpoint` (between two vertices) adds a vertex where it is dropped. */
export interface MapHandle extends MapFocus {
  id: string;
  kind: 'vertex' | 'midpoint';
}

export interface MapView extends MapFocus {
  zoom: number;
}

const POINT_MARKER_COLOR = '#d32f2f';
const DRAFT_COLOR = '#e91e63';
// The drawing goes on the map as one more layer. A real layer's name can't
// contain "/", so this one never collides with them.
const DRAFT_LAYER_NAME = '/draft';

/** The layers currently on the map, as last drawn. */
type AppliedLayers = Map<string, MapLayerData>;

const layerSourceId = (name: string) => `layer:${name}`;
// Ids of the map layers drawing one GeoJSON layer's polygons, lines and points.
const layerFillId = (name: string) => `layer:${name}:fill`;
const layerLineId = (name: string) => `layer:${name}:line`;
const layerCircleId = (name: string) => `layer:${name}:circle`;

/** Adds a GeoJSON source for the layer and the map layers that draw it. */
function addLayer(instance: MapLibreMap, { name, data, color }: MapLayerData) {
  const source = layerSourceId(name);
  instance.addSource(source, { type: 'geojson', data });
  instance.addLayer({
    id: layerFillId(name),
    type: 'fill',
    source,
    filter: ['==', '$type', 'Polygon'],
    paint: { 'fill-color': color, 'fill-opacity': 0.25 },
  });
  // Also outlines the polygons.
  instance.addLayer({
    id: layerLineId(name),
    type: 'line',
    source,
    filter: ['!=', '$type', 'Point'],
    paint: { 'line-color': color, 'line-width': 2 },
  });
  instance.addLayer({
    id: layerCircleId(name),
    type: 'circle',
    source,
    filter: ['==', '$type', 'Point'],
    paint: {
      'circle-color': color,
      'circle-radius': 5,
      'circle-stroke-color': '#ffffff',
      'circle-stroke-width': 1.5,
    },
  });
}

function recolorLayer(instance: MapLibreMap, name: string, color: string) {
  instance.setPaintProperty(layerFillId(name), 'fill-color', color);
  instance.setPaintProperty(layerLineId(name), 'line-color', color);
  instance.setPaintProperty(layerCircleId(name), 'circle-color', color);
}

function removeLayer(instance: MapLibreMap, name: string) {
  for (const id of [layerCircleId(name), layerLineId(name), layerFillId(name)]) {
    if (instance.getLayer(id)) instance.removeLayer(id);
  }
  if (instance.getSource(layerSourceId(name))) instance.removeSource(layerSourceId(name));
}

/** Makes the map show exactly `layers`, touching only what changed. `applied`
 * remembers what is on the map; the style must be loaded. */
function applyLayers(
  instance: MapLibreMap,
  applied: AppliedLayers,
  layers: readonly MapLayerData[],
) {
  const wanted = new Map(layers.map((l) => [l.name, l]));
  for (const name of [...applied.keys()]) {
    if (wanted.has(name)) continue;
    removeLayer(instance, name);
    applied.delete(name);
  }
  for (const [name, layer] of wanted) {
    const drawn = applied.get(name);
    if (!drawn) {
      addLayer(instance, layer);
    } else {
      if (drawn.data !== layer.data) {
        instance.getSource<GeoJSONSource>(layerSourceId(name))?.setData(layer.data);
      }
      if (drawn.color !== layer.color) recolorLayer(instance, name, layer.color);
    }
    applied.set(name, layer);
  }
}

/** Replaces `markers` with one draggable marker per handle and returns the new
 * ones. `onMove` gets the id of a handle and the position it is dropped at;
 * `onRemove` the id of a vertex handle that was right-clicked. */
function applyHandles(
  instance: MapLibreMap | undefined,
  MarkerCtor: typeof Marker | undefined,
  markers: readonly Marker[],
  handles: readonly MapHandle[],
  onMove: (id: string, latitude: number, longitude: number) => void,
  onRemove: (id: string) => void,
): Marker[] {
  for (const m of markers) m.remove();
  if (!instance || !MarkerCtor) return [];
  return handles.map((h) => {
    const element = document.createElement('div');
    element.className = `map-handle map-handle--${h.kind}`;
    const marker = new MarkerCtor({ element, draggable: true })
      .setLngLat([h.longitude, h.latitude])
      .addTo(instance);
    marker.on('dragend', () => {
      const { lat, lng } = marker.getLngLat();
      onMove(h.id, lat, lng);
    });
    // Not a click on the map itself, which would pick a shape.
    element.addEventListener('click', (e) => e.stopPropagation());
    if (h.kind === 'vertex') {
      element.addEventListener('contextmenu', (e) => {
        e.preventDefault();
        e.stopPropagation();
        onRemove(h.id);
      });
    }
    return marker;
  });
}

/** The index (see `draftPreview`) of the draft shape at `point`, if any. */
function pickDraftShape(instance: MapLibreMap, point: { x: number; y: number }): number | null {
  const layers = [
    layerCircleId(DRAFT_LAYER_NAME),
    layerLineId(DRAFT_LAYER_NAME),
    layerFillId(DRAFT_LAYER_NAME),
  ].filter((id) => instance.getLayer(id));
  if (layers.length === 0) return null;
  // A few pixels around the click, so thin lines and points can be hit.
  const reach = 5;
  const hits = instance.queryRenderedFeatures(
    [
      [point.x - reach, point.y - reach],
      [point.x + reach, point.y + reach],
    ],
    { layers },
  );
  const index = hits.find((f) => typeof f.properties?.index === 'number')?.properties.index;
  return typeof index === 'number' ? index : null;
}

/** Lets the user draw on the map: the cursor becomes a crosshair, and a
 * double click no longer zooms since it finishes a shape. */
function applyDrawing(instance: MapLibreMap, drawing: boolean) {
  instance.getCanvas().style.cursor = drawing ? 'crosshair' : '';
  if (drawing) instance.doubleClickZoom.disable();
  else instance.doubleClickZoom.enable();
}

/** Replaces `markers` with one marker per point and returns the new ones.
 * Draws nothing while the map isn't created yet; init then calls this again.
 * `onClick` gets the id of the point whose marker was clicked. */
function applyPoints(
  instance: MapLibreMap | undefined,
  MarkerCtor: typeof Marker | undefined,
  markers: readonly Marker[],
  points: readonly MapPoint[],
  onClick: (id: string) => void,
): Marker[] {
  for (const m of markers) m.remove();
  if (!instance || !MarkerCtor) return [];
  return points.map((p) => {
    const marker = new MarkerCtor({ color: POINT_MARKER_COLOR, scale: 0.7 })
      .setLngLat([p.longitude, p.latitude])
      .addTo(instance);
    const el = marker.getElement();
    el.style.cursor = 'pointer';
    el.addEventListener('click', (e) => {
      // Not a click on the map itself, which `MapCanvas`'s `onClick` reports.
      e.stopPropagation();
      onClick(p.id);
    });
    return marker;
  });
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
 * `points` are drawn as markers, below the focus marker; clicking one calls
 * `onPointClick` with its id.
 *
 * `layers` are GeoJSON documents drawn over the tiles, below the markers.
 *
 * `draft` is a GeoJSON document being drawn, shown over the layers in
 * `draftColor`. While `drawing`, the map shows a crosshair and a double click
 * calls `onDoubleClick` instead of zooming; the position of every click is
 * reported by `onClick`. When `onDraftShapeClick` is given, a click reports
 * the shape of the draft it hit (the `index` property of its features), or
 * null when it hit none.
 *
 * `handles` are markers to drag, shown above the points; `onHandleMove` gets
 * a handle's id and where it was dropped, `onHandleRemove` the id of a
 * vertex handle that was right-clicked.
 *
 * `initialView` overrides the default view (the map's bounds) when the map is
 * created; `onViewChange` reports the view whenever the user stops moving it. */
export default function MapCanvas({
  mapUuid,
  version,
  initialLatitude,
  initialLongitude,
  focus,
  points,
  layers,
  draft,
  draftColor,
  drawing,
  handles,
  onPointClick,
  onClick,
  onDoubleClick,
  onDraftShapeClick,
  onHandleMove,
  onHandleRemove,
  initialView,
  onViewChange,
}: {
  mapUuid: string;
  version: string;
  initialLatitude?: number;
  initialLongitude?: number;
  focus?: MapFocus | null;
  points?: readonly MapPoint[];
  layers?: readonly MapLayerData[];
  draft?: GeoJSON;
  draftColor?: string;
  drawing?: boolean;
  handles?: readonly MapHandle[];
  onPointClick?: (id: string) => void;
  onClick?: (latitude: number, longitude: number) => void;
  onDoubleClick?: () => void;
  onDraftShapeClick?: (index: number | null) => void;
  onHandleMove?: (id: string, latitude: number, longitude: number) => void;
  onHandleRemove?: (id: string) => void;
  initialView?: MapView;
  onViewChange?: (view: MapView) => void;
}) {
  const api = useApi();
  const { refreshSession, expireSession } = useAuth();
  const containerRef = useRef<HTMLDivElement | null>(null);
  // Read at init time only, so typing in a surrounding form doesn't rebuild the map.
  const [error, setError] = useState<string | null>(null);
  const initialRef = useRef({ initialLatitude, initialLongitude });
  const focusRef = useRef(focus);
  const pointsRef = useRef(points);
  // The layers and the draft, drawn together. Keeps its identity while neither
  // changes, since the map redraws whenever it changes.
  const shownLayers = useMemo<readonly MapLayerData[] | undefined>(
    () =>
      draft
        ? [
            ...(layers ?? []),
            { name: DRAFT_LAYER_NAME, data: draft, color: draftColor ?? DRAFT_COLOR },
          ]
        : layers,
    [layers, draft, draftColor],
  );
  const shownLayersRef = useRef(shownLayers);
  const drawingRef = useRef(drawing);
  // Layers can only be added once the style has loaded; `styleReady` says when
  // that is, and `appliedLayersRef` what is already drawn.
  const styleReadyRef = useRef(false);
  const appliedLayersRef = useRef<AppliedLayers>(new Map());
  const onPointClickRef = useRef(onPointClick);
  const mapRef = useRef<MapLibreMap | undefined>(undefined);
  // Guards against a burst of 401s from many tiles at once triggering
  // concurrent refresh-and-reload cycles; see the 'error' handler below.
  const reloadingTilesRef = useRef(false);
  const focusMarkerRef = useRef<Marker | undefined>(undefined);
  const markerCtorRef = useRef<typeof Marker | undefined>(undefined);
  const pointMarkersRef = useRef<Marker[]>([]);
  const onClickRef = useRef(onClick);
  const onDoubleClickRef = useRef(onDoubleClick);
  const onDraftShapeClickRef = useRef(onDraftShapeClick);
  const onHandleMoveRef = useRef(onHandleMove);
  const onHandleRemoveRef = useRef(onHandleRemove);
  const handlesRef = useRef(handles);
  const handleMarkersRef = useRef<Marker[]>([]);
  const initialViewRef = useRef(initialView);
  const onViewChangeRef = useRef(onViewChange);
  useEffect(() => {
    initialRef.current = { initialLatitude, initialLongitude };
    focusRef.current = focus;
    pointsRef.current = points;
    shownLayersRef.current = shownLayers;
    drawingRef.current = drawing;
    onPointClickRef.current = onPointClick;
    onClickRef.current = onClick;
    onDoubleClickRef.current = onDoubleClick;
    onDraftShapeClickRef.current = onDraftShapeClick;
    onHandleMoveRef.current = onHandleMove;
    onHandleRemoveRef.current = onHandleRemove;
    handlesRef.current = handles;
    initialViewRef.current = initialView;
    onViewChangeRef.current = onViewChange;
  });

  const handlePointClick = useCallback((id: string) => onPointClickRef.current?.(id), []);
  const handleMove = useCallback(
    (id: string, latitude: number, longitude: number) =>
      onHandleMoveRef.current?.(id, latitude, longitude),
    [],
  );
  const handleRemove = useCallback((id: string) => onHandleRemoveRef.current?.(id), []);

  useEffect(() => {
    const node = containerRef.current;
    if (!node) return;

    let cancelled = false;
    let instance: MapLibreMap | undefined;

    void (async () => {
      // maplibre-gl is a large dependency (~500 kB) only needed once a map is
      // actually shown, so it's loaded on demand alongside the bounds fetch
      // rather than bundled into the main chunk.
      const [maplibregl, workerUrl, bounds] = await Promise.all([
        import('maplibre-gl').then(async (mod) => {
          await import('maplibre-gl/dist/maplibre-gl.css');
          return mod;
        }),
        // MapLibre finds its worker relative to its own script, which a bundle
        // breaks; without the worker GeoJSON sources never finish loading.
        import('maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url').then((mod) => mod.default),
        api.getMapBounds(mapUuid, version).catch(() => null),
      ]);
      if (cancelled) return;
      maplibregl.setWorkerUrl(workerUrl);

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
      instance.on('style.load', () => {
        if (!instance) return;
        styleReadyRef.current = true;
        applyLayers(instance, appliedLayersRef.current, shownLayersRef.current ?? []);
      });
      instance.addControl(new maplibregl.NavigationControl());
      instance.addControl(new maplibregl.FullscreenControl());
      applyDrawing(instance, !!drawingRef.current);
      mapRef.current = instance;
      markerCtorRef.current = maplibregl.Marker;
      pointMarkersRef.current = applyPoints(
        instance,
        maplibregl.Marker,
        pointMarkersRef.current,
        pointsRef.current ?? [],
        handlePointClick,
      );
      handleMarkersRef.current = applyHandles(
        instance,
        maplibregl.Marker,
        handleMarkersRef.current,
        handlesRef.current ?? [],
        handleMove,
        handleRemove,
      );
      const focusMarker = new maplibregl.Marker();
      // Stays visible above the point marker at the same position.
      focusMarker.getElement().style.zIndex = '1';
      focusMarkerRef.current = focusMarker;
      applyFocus(instance, focusMarker, focusRef.current, false);
      instance.on('click', (e) => {
        if (onClickRef.current) onClickRef.current(e.lngLat.lat, e.lngLat.lng);
        if (instance && onDraftShapeClickRef.current) {
          onDraftShapeClickRef.current(pickDraftShape(instance, e.point));
        }
      });
      instance.on('dblclick', () => onDoubleClickRef.current?.());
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
      // auth failure means the map will stay blank. Tile requests bypass
      // ApiClient (MapLibre fetches them itself), so a 401 here - the
      // session's token expired - gets the same renew-and-retry treatment as
      // any other request, instead of just reporting the map as blocked.
      instance.on('error', (e) => {
        const status = (e.error as { status?: number } | undefined)?.status;
        if (status === 401) {
          if (reloadingTilesRef.current) return;
          reloadingTilesRef.current = true;
          void refreshSession()
            .then((renewed) => {
              if (renewed) {
                instance
                  ?.getSource<RasterTileSource>('tiles')
                  ?.setTiles([api.mapTileUrl(mapUuid, version)]);
              } else {
                expireSession();
              }
            })
            .catch(() =>
              setError('Not authorized to load map tiles. Your session may have expired.'),
            )
            .finally(() => {
              reloadingTilesRef.current = false;
            });
          return;
        }
        if (status === 403) {
          setError('Not authorized to load map tiles. Your session may have expired.');
        }
      });
    })().catch((err) => {
      if (!cancelled) setError(err instanceof Error ? err.message : 'Could not load the map.');
    });

    return () => {
      cancelled = true;
      pointMarkersRef.current = applyPoints(
        undefined,
        undefined,
        pointMarkersRef.current,
        [],
        handlePointClick,
      );
      handleMarkersRef.current = applyHandles(
        undefined,
        undefined,
        handleMarkersRef.current,
        [],
        handleMove,
        handleRemove,
      );
      instance?.remove();
      styleReadyRef.current = false;
      appliedLayersRef.current = new Map();
      mapRef.current = undefined;
      focusMarkerRef.current = undefined;
      markerCtorRef.current = undefined;
    };
  }, [
    api,
    mapUuid,
    version,
    handlePointClick,
    handleMove,
    handleRemove,
    refreshSession,
    expireSession,
  ]);

  useEffect(() => {
    applyFocus(mapRef.current, focusMarkerRef.current, focus, true);
  }, [focus]);

  useEffect(() => {
    pointMarkersRef.current = applyPoints(
      mapRef.current,
      markerCtorRef.current,
      pointMarkersRef.current,
      points ?? [],
      handlePointClick,
    );
  }, [points, handlePointClick]);

  useEffect(() => {
    handleMarkersRef.current = applyHandles(
      mapRef.current,
      markerCtorRef.current,
      handleMarkersRef.current,
      handles ?? [],
      handleMove,
      handleRemove,
    );
  }, [handles, handleMove, handleRemove]);

  useEffect(() => {
    const instance = mapRef.current;
    // Before the style has loaded, its load handler draws the latest layers.
    if (!instance || !styleReadyRef.current) return;
    applyLayers(instance, appliedLayersRef.current, shownLayers ?? []);
  }, [shownLayers]);

  useEffect(() => {
    if (mapRef.current) applyDrawing(mapRef.current, !!drawing);
  }, [drawing]);

  return (
    <>
      <ErrorBanner message={error} />
      <Box ref={containerRef} className="map-canvas" />
    </>
  );
}
