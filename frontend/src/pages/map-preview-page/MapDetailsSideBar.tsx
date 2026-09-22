import { useState } from 'react';
import MapPreviewHeader from './MapPreviewHeader.tsx';
import GeoObjectsSidebar from './GeoObjectsSidebar.tsx';
import LayersSidebar from './LayersSidebar.tsx';
import LayerDrawPanel from './LayerDrawPanel.tsx';
import MapDetailsPanel from './MapDetailsPanel.tsx';
import { Box, Tab, Tabs } from '@mui/material';
import { useTranslation } from 'react-i18next';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import { useMap } from '../../hooks/useMap.ts';

import './MapDetailsSideBar.scss';

type TabKey = 'geoObjects' | 'layers' | 'details';

export default function MapDetailsSideBar() {
  const { t } = useTranslation();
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
        <Tab value="geoObjects" label={t('mapDetailsSideBar.tabGeoObjects')} />
        <Tab value="layers" label={t('mapDetailsSideBar.tabLayers')} />
        <Tab value="details" label={t('mapDetailsSideBar.tabDetails')} />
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
