import { useParams } from 'react-router-dom';
import { useMaps } from './useMaps';
import { MapVersionsProvider } from './MapVersionsContext';
import { GeoObjectsProvider } from './GeoObjectsContext';
import MapPageNotice from './MapPageNotice';
import GeoObjectsPageContent from './geo-objects-page/GeoObjectsPageContent';

export default function GeoObjectsPage() {
  const { uuid } = useParams<{ uuid: string }>();
  const { maps } = useMaps();
  const map = maps.find((m) => m.uuid === uuid);

  if (!map) {
    return <MapPageNotice message={maps.length === 0 ? 'Loading…' : 'Map not found.'} />;
  }

  return (
    <MapVersionsProvider map={map} key={map.uuid}>
      <GeoObjectsProvider map={map}>
        <GeoObjectsPageContent map={map} />
      </GeoObjectsProvider>
    </MapVersionsProvider>
  );
}
