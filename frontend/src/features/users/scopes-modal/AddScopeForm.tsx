import { Button, FormControl, InputLabel, MenuItem, Select, Stack, TextField } from '@mui/material';
import type { MapSummary } from '../../../api/types';
import './AddScopeForm.scss';

export default function AddScopeForm({
  maps,
  addMap,
  addVersions,
  onAddMapChange,
  onAddVersionsChange,
  onAdd,
  onClear,
}: {
  maps: MapSummary[];
  addMap: string;
  addVersions: string;
  onAddMapChange: (mapUuid: string) => void;
  onAddVersionsChange: (versions: string) => void;
  onAdd: () => void;
  onClear: () => void;
}) {
  return (
    <Stack direction="row" spacing={2} useFlexGap className="add-scope-form">
      <FormControl size="small" className="add-scope-form__select">
        <InputLabel id="scope-add-map-label">Map</InputLabel>
        <Select
          labelId="scope-add-map-label"
          label="Map"
          value={addMap}
          onChange={(e) => onAddMapChange(e.target.value)}
        >
          <MenuItem value="">
            <em>None</em>
          </MenuItem>
          {maps.map((m) => (
            <MenuItem key={m.uuid} value={m.uuid}>
              {m.name}
            </MenuItem>
          ))}
        </Select>
      </FormControl>
      <TextField
        label="Versions (comma-separated, blank = all)"
        size="small"
        placeholder="e.g. 3,4"
        value={addVersions}
        onChange={(e) => onAddVersionsChange(e.target.value)}
      />
      <Button variant="contained" disabled={!addMap} onClick={onAdd}>
        Add
      </Button>
      <Button color="error" onClick={onClear}>
        Clear all (unrestrict)
      </Button>
    </Stack>
  );
}
