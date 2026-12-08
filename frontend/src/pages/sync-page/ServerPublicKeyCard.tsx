import { Paper, Stack, TextField, Typography } from '@mui/material';
import CopyButton from '../../components/CopyButton';
import ErrorBanner from '../../components/ErrorBanner';
import { useServerPublicKey } from '../../hooks/useServerPublicKey';
import './ServerPublicKeyCard.scss';

export default function ServerPublicKeyCard() {
  const { publicKeyPem, serverUuid, error } = useServerPublicKey();

  return (
    <Paper className="server-public-key-card">
      <Typography variant="h6" component="h2" gutterBottom>
        This server's public key
      </Typography>
      <Typography variant="body2" color="text.secondary" className="server-public-key-card__note">
        Generated once on first startup and persisted across restarts. Every sync remote below
        authenticates with this same key and server UUID — register both as an API key for a user on
        each remote tile server instance you want to pull from (via that instance's "API keys"
        button on its Users tab, using this server's UUID as the key's ID).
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
      <Stack
        direction="row"
        spacing={1}
        sx={{ alignItems: 'center' }}
        className="server-public-key-card__uuid"
      >
        <TextField
          fullWidth
          size="small"
          label="Server UUID"
          value={serverUuid}
          slotProps={{ input: { readOnly: true } }}
        />
        <CopyButton text={serverUuid} />
      </Stack>
      <ErrorBanner message={error} />
    </Paper>
  );
}
