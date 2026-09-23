import { Paper, Stack, TextField, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import CopyButton from '../../components/CopyButton';
import ErrorBanner from '../../components/ErrorBanner';
import { useServerPublicKey } from '../../hooks/useServerPublicKey';
import './ServerPublicKeyCard.scss';

export default function ServerPublicKeyCard() {
  const { t } = useTranslation();
  const { publicKeyPem, serverUuid, error } = useServerPublicKey();

  return (
    <Paper className="server-public-key-card">
      <Typography variant="h6" component="h2" gutterBottom>
        {t('serverPublicKeyCard.title')}
      </Typography>
      <Typography variant="body2" color="text.secondary" className="server-public-key-card__note">
        {t('serverPublicKeyCard.note')}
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
          label={t('serverPublicKeyCard.serverUuidLabel')}
          value={serverUuid}
          slotProps={{ input: { readOnly: true } }}
        />
        <CopyButton text={serverUuid} />
      </Stack>
      <ErrorBanner message={error} />
    </Paper>
  );
}
