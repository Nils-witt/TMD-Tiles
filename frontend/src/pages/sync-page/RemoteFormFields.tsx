import { TextField } from '@mui/material';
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
  return (
    <>
      <TextField
        label="Name"
        size="small"
        required
        fullWidth={fullWidth}
        value={values.name}
        onChange={(e) => onChange({ name: e.target.value })}
      />
      <TextField
        label="Base URL"
        size="small"
        placeholder="https://source.example.com"
        required
        fullWidth={fullWidth}
        className="register-remote-card__base-url-field"
        value={values.baseUrl}
        onChange={(e) => onChange({ baseUrl: e.target.value })}
      />
      <TextField
        label="Remote API key ID"
        size="small"
        placeholder="uuid returned by the remote"
        required
        fullWidth={fullWidth}
        className="register-remote-card__api-key-id-field"
        value={values.remoteApiKeyId}
        onChange={(e) => onChange({ remoteApiKeyId: e.target.value })}
      />
      <TextField
        label="Poll interval (s)"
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
