import { Button, FormControl, InputLabel, MenuItem, Select, Stack, TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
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
  const { t } = useTranslation();
  return (
    <Stack direction="row" spacing={2} useFlexGap className="add-scope-form">
      <FormControl size="small" className="add-scope-form__select">
        <InputLabel id="scope-add-map-label">{t('addScopeForm.mapLabel')}</InputLabel>
        <Select
          labelId="scope-add-map-label"
          label={t('addScopeForm.mapLabel')}
          value={addMap}
          onChange={(e) => onAddMapChange(e.target.value)}
        >
          <MenuItem value="">
            <em>{t('addScopeForm.none')}</em>
          </MenuItem>
          {maps.map((m) => (
            <MenuItem key={m.uuid} value={m.uuid}>
              {m.name}
            </MenuItem>
          ))}
        </Select>
      </FormControl>
      <TextField
        label={t('addScopeForm.versionsLabel')}
        size="small"
        placeholder="e.g. 3,4"
        value={addVersions}
        onChange={(e) => onAddVersionsChange(e.target.value)}
      />
      <Button variant="contained" disabled={!addMap} onClick={onAdd}>
        {t('common.add')}
      </Button>
      <Button color="error" onClick={onClear}>
        {t('addScopeForm.clearAll')}
      </Button>
    </Stack>
  );
}
