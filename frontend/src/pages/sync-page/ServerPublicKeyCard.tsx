import { Paper, TextField, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import ErrorBanner from '../../components/ErrorBanner';
import { useServerPublicKey } from '../../hooks/useServerPublicKey';
import './ServerPublicKeyCard.scss';

export default function ServerPublicKeyCard() {
  const { t } = useTranslation();
  const { publicKeyPem, error } = useServerPublicKey();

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
      <ErrorBanner message={error} />
    </Paper>
  );
}
