import { useEffect, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { Alert, Box, Button, Container, Paper, Typography } from '@mui/material';
import LoginIcon from '@mui/icons-material/Login';
import { useTranslation } from 'react-i18next';
import { useAuth } from '../hooks/useAuth';
import { useInstanceName } from '../hooks/useInstanceName';
import Footer from '../components/Footer';
import LanguageSwitcher from '../components/LanguageSwitcher';
import './LoginPage.scss';

export default function LoginPage() {
  const { t } = useTranslation();
  const auth = useAuth();
  const routerLocation = useLocation();
  const from = (routerLocation.state as { from?: string } | null)?.from ?? null;

  const instanceName = useInstanceName();

  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (auth.sessionMessage) {
      setError(auth.sessionMessage);
      auth.clearSessionMessage();
    }
    // Only re-run when the session-expired message actually changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [auth.sessionMessage]);

  const handleSSO = () => {
    window.location.href = '/login/oidc?redirect=' + encodeURIComponent(from ?? '/login');
  };

  return (
    <Box className="login-page">
      <Box className="login-page__language-switcher">
        <LanguageSwitcher />
      </Box>
      <Container maxWidth="xs" disableGutters>
        <Paper elevation={3}>
          <Typography variant="h5" component="h1" gutterBottom sx={{ textAlign: 'center' }}>
            {instanceName || t('nav.brandFallback')}
          </Typography>
          <Button
            type="button"
            variant="contained"
            fullWidth
            startIcon={<LoginIcon />}
            onClick={handleSSO}
          >
            {t('login.signInWithSso')}
          </Button>
          {error && <Alert severity="error">{error}</Alert>}
        </Paper>
      </Container>
      <Footer />
    </Box>
  );
}
