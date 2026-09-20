import MapPreviewHeader from './MapPreviewHeader.tsx';
import GeoObjectsSidebar from './GeoObjectsSidebar.tsx';
import { Box } from '@mui/material';
import ErrorBanner from '../../../components/ErrorBanner.tsx';
import { useMap } from '../useMap.ts';

import './MapDetailsSideBar.scss';

export default function MapDetailsSideBar() {
  const { error } = useMap();

  return (
    <Box className="MapDetailsSideBar">
      <MapPreviewHeader />
      <ErrorBanner message={error} />
      <Box>
        <GeoObjectsSidebar />
      </Box>
    </Box>
  );
}
