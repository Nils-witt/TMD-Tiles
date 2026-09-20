import { useMemo } from 'react';
import { Box, Paper } from '@mui/material';
import MapCanvas from '../MapCanvas';
import { loadMapView, saveMapView } from '../mapViewStorage';
import './MapPreviewContent.scss';

import PageNotice from '../../../components/PageNotice.tsx';
import RouteFallback from '../../../components/RouteFallback.tsx';
import { useMap } from '../useMap.ts';
import MapDetailsSideBar from './MapDetailsSideBar.tsx';

export default function MapPreviewPage() {
  const { map, loading, selectedVersion, geoObjects, selectedGeoObject, error } = useMap();

  // A new object each time the selection or the list changes, which is what
  // makes MapCanvas re-center on the selected geo object.
  const focus = useMemo(() => {
    const obj = geoObjects.find((o) => o.uuid === selectedGeoObject);
    return obj ? { latitude: obj.latitude, longitude: obj.longitude } : null;
  }, [selectedGeoObject, geoObjects]);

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
          initialView={loadMapView(map.uuid)}
          onViewChange={(view) => saveMapView(map.uuid, view)}
        />
      </Paper>
      <MapDetailsSideBar />
    </Box>
  );
}
