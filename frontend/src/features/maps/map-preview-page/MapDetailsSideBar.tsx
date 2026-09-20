import MapPreviewHeader from './MapPreviewHeader.tsx';
import GeoObjectsSidebar from './GeoObjectsSidebar.tsx';
import { Box, Tab } from '@mui/material';
import { TabContext, TabList } from '@mui/lab';
import { useState } from 'react';

import './MapDetailsSideBar.scss';

export default function MapDetailsSideBar() {
  const [value, setValue] = useState('2');

  return (
    <Box sx={{ width: '400px' }} className={'MapDetailsSideBar'}>
      <MapPreviewHeader />
      <TabContext value={value}>
        <TabList
          onChange={(_, v) => setValue(v)}
          aria-label="lab tabs"
          sx={{ borderBottom: 1, borderColor: 'divider' }}
        >
          <Tab label="Details" value="1" />
          <Tab label="Geo objects" value="2" />
        </TabList>
        <Box>
          {value == '1' && <>a</>}
          {value == '2' && <GeoObjectsSidebar />}
        </Box>
      </TabContext>
    </Box>
  );
}
