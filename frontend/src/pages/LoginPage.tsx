import { Navigate, useLocation } from 'react-router';
import { Alert, Box, Button, Container, Paper, Typography } from '@mui/material';
import { useAuth } from '../hooks/useAuth';
import { useInstanceName } from '../hooks/useInstanceName';
import { useSsoSignIn } from '../hooks/useSsoSignIn';
import { APP_NAME } from '../lib/appName';
import Footer from '../components/Footer';
import { ROUTES } from '../routes';
import './LoginPage.scss';
import SymbolIcon from '@/components/symbols/SymbolIcon';

export default function LoginPage() {
  const auth = useAuth();
  const routerLocation = useLocation();
  const from = (routerLocation.state as { from?: string } | null)?.from ?? null;

  const instanceName = useInstanceName();

  const { signIn, submitting, error } = useSsoSignIn();

  // Why the last session ended stays until the next sign-in attempt, which
  // clears it.
  const shownError = error ?? auth.sessionMessage;

  if (auth.isAuthenticated) return <Navigate to={from ?? ROUTES.root} replace />;

  return (
    <Box className="login-page">
      <Container maxWidth="xs" disableGutters>
        <Paper elevation={3}>
          <Typography variant="h5" component="h1" gutterBottom sx={{ textAlign: 'center' }}>
            {instanceName || APP_NAME}
          </Typography>
          <Button
            type="button"
            variant="contained"
            fullWidth
            disabled={submitting}
            startIcon={<SymbolIcon name="login" />}
            onClick={() => void signIn(from)}
          >
            {submitting ? 'Signing in…' : 'Sign in with SSO'}
          </Button>
          {shownError && <Alert severity="error">{shownError}</Alert>}
        </Paper>
      </Container>
      <Footer />
    </Box>
  );
}
