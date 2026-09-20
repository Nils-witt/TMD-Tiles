import { Paper, TextField, Typography } from '@mui/material';
import ErrorBanner from '../../components/ErrorBanner';
import { useServerPublicKey } from '../../hooks/useServerPublicKey';
import './ServerPublicKeyCard.scss';

export default function ServerPublicKeyCard() {
  const { publicKeyPem, error } = useServerPublicKey();

  return (
    <Paper className="server-public-key-card">
      <Typography variant="h6" component="h2" gutterBottom>
        This server's public key
      </Typography>
      <Typography variant="body2" color="text.secondary" className="server-public-key-card__note">
        Generated once on first startup and persisted across restarts. Every sync remote below
        authenticates with this same key — register it as an API key for a user on each remote
        tileserve-go instance you want to pull from (via that instance's "API keys" button on its
        Users tab), then paste the key ID that call returns into "Remote API key ID" when
        registering the remote.
      </Typography>
      <TextField
        fullWidth
        multiline
        minRows={6}
        value={publicKeyPem}
        slotProps={{
          input: { readOnly: true, className: 'server-public-key-card__key-input' },
        }}
      />
      <ErrorBanner message={error} />
    </Paper>
  );
}
