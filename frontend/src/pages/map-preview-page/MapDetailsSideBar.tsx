import { useState } from 'react';
import MapPreviewHeader from './MapPreviewHeader.tsx';
import GeoObjectsSidebar from './GeoObjectsSidebar.tsx';
import LayersSidebar from './LayersSidebar.tsx';
import LayerDrawPanel from './LayerDrawPanel.tsx';
import MapDetailsPanel from './MapDetailsPanel.tsx';
import { Box, Tab, Tabs } from '@mui/material';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import { useMap } from '../../hooks/useMap.ts';

import './MapDetailsSideBar.scss';

type TabKey = 'geoObjects' | 'layers' | 'details';

export default function MapDetailsSideBar() {
  const { error, layerDraft } = useMap();
  const [tab, setTab] = useState<TabKey>('geoObjects');

  return (
    <Box className="MapDetailsSideBar">
      <MapPreviewHeader />
      <ErrorBanner message={error} />
      <Tabs
        value={tab}
        onChange={(_, value: TabKey) => setTab(value)}
        variant="fullWidth"
        className="MapDetailsSideBar__tabs"
      >
        <Tab value="geoObjects" label="Geo objects" />
        <Tab value="layers" label="Layers" />
        <Tab value="details" label="Map details" />
      </Tabs>
      {/* Whichever tab is open: the map keeps taking clicks while drawing. */}
      {layerDraft.draft && <LayerDrawPanel />}
      <Box>
        {tab === 'geoObjects' && <GeoObjectsSidebar />}
        {tab === 'layers' && <LayersSidebar />}
        {tab === 'details' && <MapDetailsPanel />}
      </Box>
    </Box>
  );
}
