import { Checkbox, FormControlLabel, Stack, Typography } from '@mui/material';
import './SyncModeOptions.scss';

export default function SyncModeOptions({
  syncAll,
  syncNew,
  onSyncAllChange,
  onSyncNewChange,
}: {
  syncAll: boolean;
  syncNew: boolean;
  onSyncAllChange: (checked: boolean) => void;
  onSyncNewChange: (checked: boolean) => void;
}) {
  return (
    <>
      <Stack direction="row" spacing={2} className="sync-mode-options__options">
        <FormControlLabel
          control={
            <Checkbox checked={syncAll} onChange={(e) => onSyncAllChange(e.target.checked)} />
          }
          label="Sync all maps"
        />
        <FormControlLabel
          control={
            <Checkbox
              checked={syncNew}
              disabled={syncAll}
              onChange={(e) => onSyncNewChange(e.target.checked)}
            />
          }
          label="Automatically sync new maps"
        />
      </Stack>
      <Typography variant="body2" color="text.secondary" className="sync-mode-options__note">
        With "Sync all maps" off, only the maps checked below are mirrored. "Automatically sync new
        maps" additionally mirrors any map first noticed on the remote from then on, even if it
        isn't checked.
      </Typography>
    </>
  );
}
