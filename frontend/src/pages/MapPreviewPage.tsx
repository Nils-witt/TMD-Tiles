import { useMemo } from 'react';
import { Box, Paper } from '@mui/material';
import MapCanvas from '../features/maps/MapCanvas';
import { draftPreview } from '../features/maps/layerDraft';
import { loadMapView, saveMapView } from '../features/maps/mapViewStorage';
import './MapPreviewPage.scss';

import PageNotice from '../components/PageNotice.tsx';
import RouteFallback from '../components/RouteFallback.tsx';
import { useMap } from '../hooks/useMap.ts';
import MapDetailsSideBar from './map-preview-page/MapDetailsSideBar.tsx';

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
    layerDraft,
    error,
  } = useMap();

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

  const { draft, click: drawClick, finishShape } = layerDraft;
  const draftShapes = useMemo(() => (draft ? draftPreview(draft) : undefined), [draft]);

  if (loading) return <RouteFallback />;
  if (!map) {
    return <PageNotice message={'Map not found.'} />;
  }
  if (!selectedVersion) {
    if (error) return <PageNotice message={error} />;
    // The map lists a current version, so its version list is still loading.
    if (map.currentVersion) return <RouteFallback />;
    return <PageNotice message={'This map has no uploaded version yet.'} />;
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
          layers={layerData}
          draft={draftShapes}
          drawing={!!draft}
          onPointClick={(id) => setSelectedGeoObjects([id])}
          onClick={draft ? drawClick : undefined}
          onDoubleClick={draft ? finishShape : undefined}
          initialView={loadMapView(map.uuid)}
          onViewChange={(view) => saveMapView(map.uuid, view)}
        />
      </Paper>
      <MapDetailsSideBar />
    </Box>
  );
}
