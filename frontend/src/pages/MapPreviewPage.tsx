import { useMemo } from 'react';
import { Box, Paper } from '@mui/material';
import MapCanvas from '../features/maps/MapCanvas';
import { draftHandles, draftPreview } from '../features/maps/layerDraft';
import type { MapHandle } from '../features/maps/MapCanvas';
import { loadMapView, saveMapView } from '../features/maps/mapViewStorage';
import './MapPreviewPage.scss';

import PageNotice from '../components/PageNotice.tsx';
import RouteFallback from '../components/RouteFallback.tsx';
import { useMap } from '../hooks/useMap.ts';
import MapDetailsSideBar from './map-preview-page/MapDetailsSideBar.tsx';
import VersionsModalContent from '../features/maps/versions-modal/VersionsModalContent.tsx';
import { useCurrentPermissions } from '../hooks/useCurrentPermissions.ts';
import { mapAccess } from '../features/maps/mapAccess.ts';

const NO_HANDLES: MapHandle[] = [];

export default function MapPreviewPage() {
  const {
    map,
    loading,
    selectedVersion,
    geoObjects,
    filteredGeoObjects,
    showGeoObjectsOnMap,
    selectedGeoObjects,
    setSelectedGeoObjects,
    layerData,
    layerColors,
    layerDraft,
    error,
    reloadVersions,
  } = useMap();

  const { isAdmin } = useCurrentPermissions();

  // A new object each time the selection or the list changes, which is what
  // makes MapCanvas re-center on the (last) selected geo object.
  const focus = useMemo(() => {
    const focusId = selectedGeoObjects[selectedGeoObjects.length - 1];
    const obj = geoObjects.find((o) => o.uuid === focusId);
    return obj ? { latitude: obj.latitude, longitude: obj.longitude } : null;
  }, [selectedGeoObjects, geoObjects]);

  // Positions of every geo object shown in the sidebar list, or none when the
  // toggle is off. Memoized so MapCanvas only redraws when they really change.
  const points = useMemo(
    () =>
      showGeoObjectsOnMap
        ? filteredGeoObjects.map((o) => ({
            id: o.uuid,
            latitude: o.latitude,
            longitude: o.longitude,
          }))
        : [],
    [showGeoObjectsOnMap, filteredGeoObjects],
  );

  const { draft, click: drawClick, finishShape, select, moveHandle, removeVertex } = layerDraft;
  const selecting = draft?.tool === 'select';

  // What is drawn only changes with the shapes, not with the selection.
  const draftTool = draft?.tool;
  const draftFeatures = draft?.features;
  const draftVertices = draft?.vertices;
  const draftShapes = useMemo(
    () =>
      draftTool && draftFeatures && draftVertices
        ? draftPreview({ tool: draftTool, features: draftFeatures, vertices: draftVertices })
        : undefined,
    [draftTool, draftFeatures, draftVertices],
  );

  const handles = useMemo(
    () =>
      draft
        ? draftHandles(draft).map(({ id, kind, position }): MapHandle => ({
            id,
            kind,
            longitude: position[0]!,
            latitude: position[1]!,
          }))
        : NO_HANDLES,
    [draft],
  );

  // The layer being edited is drawn as part of the draft instead.
  const editedLayer = draft?.editing?.name;
  const shownLayers = useMemo(
    () => (editedLayer ? layerData.filter((l) => l.name !== editedLayer) : layerData),
    [layerData, editedLayer],
  );
  const draftColor = editedLayer ? layerColors[editedLayer] : undefined;

  if (loading) return <RouteFallback />;
  if (!map) {
    return <PageNotice message="Map not found." />;
  }
  if (!selectedVersion) {
    if (error) return <PageNotice message={error} />;
    // The map lists a current version, so its version list is still loading.
    if (map.currentVersion) return <RouteFallback />;
    return (
      <>
        <PageNotice message="This map has no uploaded version yet." />
        {/* Without a version the map's other tabs don't show, so this is the
            only place to upload the first one. */}
        {(isAdmin || mapAccess(map).canUploadVersion) && (
          <VersionsModalContent
            map={map}
            isAdmin={isAdmin}
            onClose={() => void 0}
            onUploaded={() => reloadVersions()}
          />
        )}
      </>
    );
  }
  return (
    <Box className="map-preview-page">
      <Paper className="map-preview-content">
        <MapCanvas
          key={`${map.uuid}/${selectedVersion.version}`}
          mapUuid={map.uuid}
          version={selectedVersion.version}
          focus={focus}
          points={points}
          layers={shownLayers}
          draft={draftShapes}
          draftColor={draftColor}
          drawing={!!draft && !selecting}
          handles={handles}
          onPointClick={(id) => setSelectedGeoObjects([id])}
          onClick={draft && !selecting ? drawClick : undefined}
          onDoubleClick={draft && !selecting ? finishShape : undefined}
          onDraftShapeClick={selecting ? select : undefined}
          onHandleMove={moveHandle}
          onHandleRemove={removeVertex}
          initialView={loadMapView(map.uuid)}
          onViewChange={(view) => saveMapView(map.uuid, view)}
        />
      </Paper>
      <MapDetailsSideBar />
    </Box>
  );
}
