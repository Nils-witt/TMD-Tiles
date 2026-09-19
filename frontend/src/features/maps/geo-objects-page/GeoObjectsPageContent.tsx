import { useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Button,
  FormControl,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Stack,
  Typography,
} from '@mui/material';
import type { GeoObject, MapSummary } from '../../../api/types';
import ErrorBanner from '../../../components/ErrorBanner';
import { useGeoObjects } from '../useGeoObjects';
import GeoObjectDialog from '../GeoObjectDialog';
import GeoObjectsTable from './GeoObjectsTable';
import './GeoObjectsPageContent.scss';

export default function GeoObjectsPageContent({ map }: { map: MapSummary }) {
  const {
    versions,
    version,
    setVersion,
    objects,
    selected,
    error,
    toggleSelect,
    toggleSelectAll,
    saveObject,
    createObject,
    deleteObject,
    deleteSelected,
  } = useGeoObjects();

  const [editing, setEditing] = useState<GeoObject | 'new' | null>(null);

  const submitDialog = (payload: Partial<GeoObject>) =>
    editing && editing !== 'new' ? saveObject(editing.uuid, payload) : createObject(payload);

  return (
    <Paper className="geo-objects-page-content">
      <Stack direction="row" className="geo-objects-page-content__header">
        <Typography variant="h6" component="h2">
          Geo objects — {map.name}
        </Typography>
        <Button component={Link} to="/ui/maps" size="small">
          Back to maps
        </Button>
      </Stack>
      <ErrorBanner message={error} />
      <Stack direction="row" spacing={2} className="geo-objects-page-content__filters">
        <FormControl size="small" className="geo-objects-page-content__version-select">
          <InputLabel id="geo-version-label">Version</InputLabel>
          <Select
            labelId="geo-version-label"
            label="Version"
            value={version}
            onChange={(e) => setVersion(e.target.value)}
          >
            {versions.map((v) => (
              <MenuItem key={v} value={v}>
                v{v}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      </Stack>
      <Stack direction="row" spacing={1} className="geo-objects-page-content__actions">
        <Button variant="contained" size="small" onClick={() => setEditing('new')}>
          Add geo object
        </Button>
        <Button
          variant="contained"
          color="error"
          size="small"
          disabled={selected.size === 0}
          onClick={deleteSelected}
        >
          Delete selected ({selected.size})
        </Button>
      </Stack>
      <GeoObjectsTable
        objects={objects}
        selected={selected}
        onToggleSelect={toggleSelect}
        onToggleSelectAll={toggleSelectAll}
        onEdit={setEditing}
        onDelete={deleteObject}
      />

      <GeoObjectDialog
        open={editing !== null}
        map={map}
        version={version}
        geoObject={editing && editing !== 'new' ? editing : undefined}
        onClose={() => setEditing(null)}
        onSubmit={submitDialog}
      />
    </Paper>
  );
}
