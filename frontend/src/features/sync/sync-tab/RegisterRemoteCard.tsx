import { useState, type FormEvent } from 'react';
import {
  Button,
  Checkbox,
  FormControlLabel,
  Paper,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import { useApi } from '../../../api/useApi';
import { useSyncRemotes } from '../useSyncRemotes';
import './RegisterRemoteCard.scss';

export default function RegisterRemoteCard({
  onError,
}: {
  /** Receives the failure message (or null when a new attempt starts). */
  onError: (message: string | null) => void;
}) {
  const api = useApi();
  const { reloadRemotes } = useSyncRemotes();

  const [name, setName] = useState('');
  const [baseUrl, setBaseUrl] = useState('');
  const [remoteApiKeyId, setRemoteApiKeyId] = useState('');
  const [pollIntervalSec, setPollIntervalSec] = useState('300');
  const [enabled, setEnabled] = useState(true);

  const createRemote = async (e: FormEvent) => {
    e.preventDefault();
    onError(null);
    try {
      await api.createSyncRemote({
        name,
        baseUrl,
        remoteApiKeyId,
        pollIntervalSec: parseInt(pollIntervalSec, 10),
        enabled,
        // A freshly registered remote starts in "sync everything" mode;
        // use "Select maps" afterwards to narrow it down.
        syncAllMaps: true,
        syncNewMaps: false,
        // Geo-object syncing starts opted out too.
        syncGeoObjects: false,
      });
      setName('');
      setBaseUrl('');
      setRemoteApiKeyId('');
      setPollIntervalSec('300');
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
        <TextField
          label="Name"
          size="small"
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <TextField
          label="Base URL"
          size="small"
          placeholder="https://source.example.com"
          required
          className="register-remote-card__base-url-field"
          value={baseUrl}
          onChange={(e) => setBaseUrl(e.target.value)}
        />
        <TextField
          label="Remote API key ID"
          size="small"
          placeholder="uuid returned by the remote"
          required
          className="register-remote-card__api-key-id-field"
          value={remoteApiKeyId}
          onChange={(e) => setRemoteApiKeyId(e.target.value)}
        />
        <TextField
          label="Poll interval (s)"
          type="number"
          size="small"
          required
          slotProps={{ htmlInput: { min: 1 } }}
          value={pollIntervalSec}
          onChange={(e) => setPollIntervalSec(e.target.value)}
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
