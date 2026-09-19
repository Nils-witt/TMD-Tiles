import { FormControl, InputLabel, MenuItem, Select, Stack, Typography } from '@mui/material';
import type { MapSummary } from '../../../api/types';
import './MapPreviewHeader.scss';

export default function MapPreviewHeader({
  map,
  versions,
  version,
  onVersionChange,
  versionDisabled,
}: {
  map: MapSummary;
  versions: string[];
  version: string;
  onVersionChange: (version: string) => void;
  versionDisabled: boolean;
}) {
  return (
    <Stack direction="row" className="map-preview-header">
      <Typography variant="h6" component="h2">
        {map.name}
      </Typography>
      <Stack direction="row" spacing={2} className="map-preview-header__controls">
        <FormControl size="small" className="map-preview-header__version-select">
          <InputLabel id="preview-version-label">Version</InputLabel>
          <Select
            labelId="preview-version-label"
            label="Version"
            value={version}
            disabled={versionDisabled}
            onChange={(e) => onVersionChange(e.target.value)}
          >
            {versions.map((v) => (
              <MenuItem key={v} value={v}>
                v{v}
                {v === map.currentVersion ? ' (current)' : ''}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      </Stack>
    </Stack>
  );
}
