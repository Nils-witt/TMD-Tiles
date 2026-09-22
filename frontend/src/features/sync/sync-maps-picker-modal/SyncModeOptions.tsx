import { Checkbox, FormControlLabel, Stack, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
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
  const { t } = useTranslation();
  return (
    <>
      <Stack direction="row" spacing={2} className="sync-mode-options__options">
        <FormControlLabel
          control={
            <Checkbox checked={syncAll} onChange={(e) => onSyncAllChange(e.target.checked)} />
          }
          label={t('syncModeOptions.syncAll')}
        />
        <FormControlLabel
          control={
            <Checkbox
              checked={syncNew}
              disabled={syncAll}
              onChange={(e) => onSyncNewChange(e.target.checked)}
            />
          }
          label={t('syncModeOptions.syncNew')}
        />
      </Stack>
      <Typography variant="body2" color="text.secondary" className="sync-mode-options__note">
        {t('syncModeOptions.note')}
      </Typography>
    </>
  );
}
