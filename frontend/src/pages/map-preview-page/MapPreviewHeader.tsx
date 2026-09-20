import { useState } from 'react';
import {
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Tooltip,
  Typography,
} from '@mui/material';
import LayersIcon from '@mui/icons-material/Layers';
import './MapPreviewHeader.scss';
import { useMap } from '../../hooks/useMap.ts';
import { useMaps } from '../../hooks/useMaps.ts';
import { useCurrentPermissions } from '../../hooks/useCurrentPermissions.ts';
import VersionsModalContent from '../../features/maps/versions-modal/VersionsModalContent.tsx';
import type { MapVersion } from '../../api/types.ts';

export default function MapPreviewHeader() {
  const { map, selectedVersion, versions, setSelectedVersion } = useMap();
  const { reloadMaps } = useMaps();
  const { isAdmin } = useCurrentPermissions();
  const [versionsOpen, setVersionsOpen] = useState(false);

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
          <InputLabel id="preview-version-label">Version</InputLabel>
          <Select
            labelId="preview-version-label"
            label="Version"
            value={selectedVersion?.version || ''}
            onChange={(e) => onVersionChange(e.target.value)}
          >
            {versions.map((version) => (
              <MenuItem key={'version.' + version.version} value={version.version}>
                {version.version}
                {version.version === map.currentVersion ? ' (current)' : ''}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <Tooltip title="Manage versions">
          <IconButton aria-label="Manage versions" onClick={() => setVersionsOpen(true)}>
            <LayersIcon />
          </IconButton>
        </Tooltip>
      </Stack>
      {versionsOpen && (
        <VersionsModalContent
          map={map}
          isAdmin={isAdmin}
          onClose={() => setVersionsOpen(false)}
          onUploaded={() => void reloadMaps()}
        />
      )}
    </Stack>
  );
}
