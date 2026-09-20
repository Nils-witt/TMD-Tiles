import { useEffect, useState } from 'react';
import { Box, Paper } from '@mui/material';
import type { GeoObject } from '../../../api/types';
import MapCanvas, { type MapFocus } from '../MapCanvas';
import { loadMapView, saveMapView } from '../mapViewStorage';
import './MapPreviewContent.scss';

import MapPageNotice from '../MapPageNotice.tsx';
import { useMap } from '../../../context/MapContext.tsx';
import MapDetailsSideBar from './MapDetailsSideBar.tsx';

export default function MapPreviewPage() {
  const { map, selectedVersion, geoObjects, selectedGeoObject, saveGeoObject } = useMap();

  const [focus, setFocus] = useState<(MapFocus & { uuid: string }) | null>(null);

  const [selectNewObjectPosition, setSelectNewObjectPosition] = useState<string | null>(null);

  useEffect(() => {
    if (selectedGeoObject) {
      const obj = geoObjects.find((o) => o.uuid === selectedGeoObject);
      if (obj) {
        setFocus({ uuid: obj.uuid, latitude: obj.latitude, longitude: obj.longitude });
      } else {
        setFocus(null);
      }
    } else {
      setFocus(null);
    }
  }, [selectedGeoObject, geoObjects]);

  // Called as soon as the user picks a position on the map (click or marker drag).
  const savePosition = async (latitude: number, longitude: number) => {
    try {
      const toUpdate: GeoObject | undefined = geoObjects.find(
        (o) => o.uuid === selectNewObjectPosition,
      );
      if (!toUpdate) return;
      const { uuid, ...fields } = toUpdate;
      await saveGeoObject({ ...fields, latitude, longitude });
      // await saveObject(uuid, {...fields, latitude, longitude});
      setFocus({ uuid, latitude, longitude });
    } catch {
      if (focus) setFocus({ ...focus });
    }
  };
  const onMapClick = (latitude: number, longitude: number) => {
    setSelectNewObjectPosition(null);
    if (selectNewObjectPosition) {
      void savePosition(latitude, longitude);
      setSelectNewObjectPosition(null);
    }
  };
  if (!map) {
    return <MapPageNotice message={'Map not found.'} />;
  }
  return (
    <Box className="map-preview-page">
      <Paper className="map-preview-content">
        <MapCanvas
          key={`${map.uuid}/${selectedVersion?.version}`}
          mapUuid={map.uuid}
          version={selectedVersion?.version ?? ''}
          focus={focus}
          initialView={loadMapView(map.uuid)}
          onViewChange={(view) => saveMapView(map.uuid, view)}
          onClick={(latitude, longitude) => onMapClick(latitude, longitude)}
        />
      </Paper>
      <MapDetailsSideBar />
    </Box>
  );
}
