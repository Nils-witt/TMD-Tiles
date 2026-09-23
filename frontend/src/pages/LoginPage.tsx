import { useEffect, useState, type SubmitEvent } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import {
  Alert,
  Box,
  Button,
  Container,
  Divider,
  Paper,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import LoginIcon from '@mui/icons-material/Login';
import { useTranslation } from 'react-i18next';
import { useAuth } from '../hooks/useAuth';
import { useAuthMethods } from '../hooks/useAuthMethods';
import { useInstanceName } from '../hooks/useInstanceName';
import Footer from '../components/Footer';
import LanguageSwitcher from '../components/LanguageSwitcher';
import './LoginPage.scss';
import { ROUTES } from '../routes';

export default function LoginPage() {
  const { t } = useTranslation();
  const auth = useAuth();
  const authMethods = useAuthMethods();
  const routerLocation = useLocation();
  const from = (routerLocation.state as { from?: string } | null)?.from ?? null;

  const navigate = useNavigate();

  const instanceName = useInstanceName();

  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (auth.sessionMessage) {
      setError(auth.sessionMessage);
      auth.clearSessionMessage();
    }
    // Only re-run when the session-expired message actually changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [auth.sessionMessage]);

  const handleSubmit = async (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await auth.login(username, password);
      await navigate(from ?? ROUTES.root, { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : t('login.loginFailed'));
    } finally {
      setSubmitting(false);
    }
  };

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
          <Box component="form" onSubmit={handleSubmit} noValidate>
            <Stack spacing={2}>
              <TextField
                id="username"
                label={t('login.usernameLabel')}
                autoComplete="username"
                required
                fullWidth
                value={username}
                onChange={(e) => setUsername(e.target.value)}
              />
              <TextField
                id="password"
                label={t('login.passwordLabel')}
                type="password"
                autoComplete="current-password"
                required
                fullWidth
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
              <Button
                type="submit"
                variant="contained"
                fullWidth
                disabled={submitting}
                startIcon={<LoginIcon />}
              >
                {submitting ? t('login.signingIn') : t('login.signIn')}
              </Button>
            </Stack>
          </Box>
          {authMethods.oidc && (
            <>
              <Divider>{t('login.or')}</Divider>
              <Button type="button" variant="outlined" fullWidth onClick={handleSSO}>
                {t('login.signInWithSso')}
              </Button>
            </>
          )}
          {error && <Alert severity="error">{error}</Alert>}
        </Paper>
      </Container>
      <Footer />
    </Box>
  );
}
