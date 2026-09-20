import { useState, type FormEvent } from 'react';
import { Button, Checkbox, FormControlLabel, Paper, Stack, Typography } from '@mui/material';
import { useApi } from '../../hooks/useApi';
import { useSyncRemotes } from '../../hooks/useSyncRemotes';
import RemoteFormFields from './RemoteFormFields';
import { parsePollInterval, type RemoteFormValues } from './remoteForm';
import './RegisterRemoteCard.scss';

const emptyValues: RemoteFormValues = {
  name: '',
  baseUrl: '',
  remoteApiKeyId: '',
  pollIntervalSec: '300',
};

export default function RegisterRemoteCard({
  onError,
}: {
  /** Receives the failure message (or null when a new attempt starts). */
  onError: (message: string | null) => void;
}) {
  const api = useApi();
  const { reloadRemotes } = useSyncRemotes();

  const [values, setValues] = useState<RemoteFormValues>(emptyValues);
  const [enabled, setEnabled] = useState(true);

  const createRemote = async (e: FormEvent) => {
    e.preventDefault();
    const pollIntervalSec = parsePollInterval(values.pollIntervalSec);
    if (pollIntervalSec === null) {
      onError('Poll interval must be a whole number of seconds, at least 1.');
      return;
    }
    onError(null);
    try {
      await api.createSyncRemote({
        name: values.name,
        baseUrl: values.baseUrl,
        remoteApiKeyId: values.remoteApiKeyId,
        pollIntervalSec,
        enabled,
        // A freshly registered remote starts in "sync everything" mode;
        // use "Select maps" afterwards to narrow it down.
        syncAllMaps: true,
        syncNewMaps: false,
        // Geo-object syncing starts opted out too.
        syncGeoObjects: false,
      });
      setValues(emptyValues);
      setEnabled(true);
      await reloadRemotes();
    } catch (err) {
      onError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <Paper className="register-remote-card">
      <Typography variant="h6" component="h2" gutterBottom>
        Register sync remote
      </Typography>
      <Typography variant="body2" color="text.secondary" className="register-remote-card__note">
        Pulls a full mirror of every map visible to a registered API key on another tileserve-go
        instance — versions and aliases included, under the same map UUIDs. This server signs its
        own short-lived JWTs using its persistent key pair shown above; register that public key as
        an API key for a user on the remote instance, then paste the key ID that call returns into
        "Remote API key ID" below.
      </Typography>
      <Stack
        component="form"
        direction="row"
        spacing={2}
        useFlexGap
        className="register-remote-card__form"
        onSubmit={createRemote}
      >
        <RemoteFormFields
          values={values}
          onChange={(patch) => setValues((v) => ({ ...v, ...patch }))}
        />
        <FormControlLabel
          control={<Checkbox checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />}
          label="Enabled"
        />
        <Button type="submit" variant="contained">
          Register
        </Button>
      </Stack>
    </Paper>
  );
}
