import { TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { RemoteFormValues } from './remoteForm';

/** The text fields shared by "register" and "edit" for a sync remote. Renders
 * them as siblings, so the parent decides the layout. */
export default function RemoteFormFields({
  values,
  onChange,
  fullWidth,
}: {
  values: RemoteFormValues;
  onChange: (patch: Partial<RemoteFormValues>) => void;
  fullWidth?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      <TextField
        label={t('common.name')}
        size="small"
        required
        fullWidth={fullWidth}
        value={values.name}
        onChange={(e) => onChange({ name: e.target.value })}
      />
      <TextField
        label={t('syncRemote.baseUrlLabel')}
        size="small"
        placeholder="https://source.example.com"
        required
        fullWidth={fullWidth}
        className="register-remote-card__base-url-field"
        value={values.baseUrl}
        onChange={(e) => onChange({ baseUrl: e.target.value })}
      />
      <TextField
        label={t('syncRemote.remoteApiKeyIdLabel')}
        size="small"
        placeholder={t('syncRemote.remoteApiKeyIdPlaceholder')}
        required
        fullWidth={fullWidth}
        className="register-remote-card__api-key-id-field"
        value={values.remoteApiKeyId}
        onChange={(e) => onChange({ remoteApiKeyId: e.target.value })}
      />
      <TextField
        label={t('syncRemote.pollIntervalLabel')}
        type="number"
        size="small"
        required
        fullWidth={fullWidth}
        slotProps={{ htmlInput: { min: 1, step: 1 } }}
        value={values.pollIntervalSec}
        onChange={(e) => onChange({ pollIntervalSec: e.target.value })}
      />
    </>
  );
}
