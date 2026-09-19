import { useCallback, useState } from 'react';
import { Box, Paper } from '@mui/material';
import type { GeoObject, MapSummary } from '../../../api/types';
import { GeoObjectsProvider } from '../GeoObjectsContext';
import { useGeoObjects } from '../useGeoObjects';
import MapCanvas, { type MapFocus } from '../MapCanvas';
import { loadMapView, saveMapView } from '../mapViewStorage';
import GeoObjectDialog from '../GeoObjectDialog';
import GeoObjectsSidebar from './GeoObjectsSidebar';
import MapPreviewHeader from './MapPreviewHeader';
import './MapPreviewContent.scss';

import { useParams } from 'react-router-dom';
import MapPageNotice from '../MapPageNotice.tsx';
import { useMaps } from '../useMaps.ts';
import { MapVersionsProvider } from '../MapVersionsContext.tsx';

export default function MapPreviewPage() {
  const { uuid } = useParams<{ uuid: string }>();
  const { maps } = useMaps();
  const map = maps.find((m) => m.uuid === uuid);

  if (!map || !map.currentVersion) {
    return (
      <MapPageNotice
        message={
          !map ? (maps.length === 0 ? 'Loading…' : 'Map not found.') : 'No uploaded version yet.'
        }
      />
    );
  }

  return (
    <MapVersionsProvider map={map} key={map.uuid}>
      <GeoObjectsProvider map={map}>
        <MapPreviewContent map={map} />
      </GeoObjectsProvider>
    </MapVersionsProvider>
  );
}

function MapPreviewContent({ map }: { map: MapSummary }) {
  const { versions, version, setVersion, objects, saveObject, createObject } = useGeoObjects();

  const [focus, setFocus] = useState<(MapFocus & { uuid: string }) | null>(null);
  const [creating, setCreating] = useState(false);

  const [selectNewObjectPosition, setSelectNewObjectPosition] = useState<string | null>(null);

  const startMove = useCallback((uuid: string) => {
    setSelectNewObjectPosition(uuid);
    setFocus(null);
  }, []);

  // Called as soon as the user picks a position on the map (click or marker drag).
  const savePosition = async (latitude: number, longitude: number) => {
    try {
      const toUpdate: GeoObject | undefined = objects.find(
        (o) => o.uuid === selectNewObjectPosition,
      );
      if (!toUpdate) return;
      const { uuid, ...fields } = toUpdate;
      await saveObject(uuid, { ...fields, latitude, longitude });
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
  return (
    <Box className="map-preview-page">
      <Paper className="map-preview-content">
        <MapCanvas
          key={`${map.uuid}/${version}`}
          mapUuid={map.uuid}
          version={version}
          focus={focus}
          initialView={loadMapView(map.uuid)}
          onViewChange={(view) => saveMapView(map.uuid, view)}
          onClick={(latitude, longitude) => onMapClick(latitude, longitude)}
        />
      </Paper>
      <Box>
        <MapPreviewHeader
          map={map}
          versions={versions}
          version={version}
          onVersionChange={(v) => {
            setVersion(v);
            setFocus(null);
          }}
          versionDisabled={selectNewObjectPosition !== null}
        />
        <GeoObjectsSidebar
          objects={objects}
          selectedUuid={focus?.uuid ?? null}
          onSelect={(o) => setFocus({ uuid: o.uuid, latitude: o.latitude, longitude: o.longitude })}
          onMoveObject={(uuid: string) => startMove(uuid)}
          onCreateObject={() => setCreating(true)}
          disabled={selectNewObjectPosition !== null}
        />
      </Box>
      <GeoObjectDialog
        open={creating}
        map={map}
        version={version}
        onClose={() => setCreating(false)}
        onSubmit={createObject}
      />
    </Box>
  );
}
