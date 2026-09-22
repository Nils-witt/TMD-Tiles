import { FormControl, InputLabel, MenuItem, Select, Stack, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';

import './MapPreviewHeader.scss';
import { useMap } from '../../hooks/useMap.ts';

import type { MapVersion } from '../../api/types.ts';

export default function MapPreviewHeader() {
  const { t } = useTranslation();
  const { map, selectedVersion, versions, setSelectedVersion } = useMap();

  const onVersionChange = (val: string | MapVersion | null) => {
    if (typeof val === 'string') {
      const version = versions.find((v) => v.version === val);
      if (version) setSelectedVersion(version);
    } else {
      setSelectedVersion(val);
    }
  };

  if (!map) return null;
  return (
    <Stack direction="row" className="map-preview-header">
      <Typography variant="h6" component="h2">
        {map.name}
      </Typography>
      <Stack direction="row" spacing={2} className="map-preview-header__controls">
        <FormControl size="small" className="map-preview-header__version-select">
          <InputLabel id="preview-version-label">{t('mapsList.versionLabel')}</InputLabel>
          <Select
            labelId="preview-version-label"
            label={t('mapsList.versionLabel')}
            value={selectedVersion?.version || ''}
            onChange={(e) => onVersionChange(e.target.value)}
          >
            {versions.map((version) => (
              <MenuItem key={'version.' + version.version} value={version.version}>
                {version.version}
                {version.version === map.currentVersion ? ` (${t('mapPreview.current')})` : ''}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      </Stack>
    </Stack>
  );
}
