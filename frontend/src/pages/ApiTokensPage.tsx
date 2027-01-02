import { useState } from 'react';
import { Box, Button, Typography } from '@mui/material';
import type { ApiToken, ApiTokenInput } from '../api/types';
import ErrorBanner from '../components/ErrorBanner';
import ApiTokenSecretDialog from '../features/api-tokens/ApiTokenSecretDialog';
import ApiTokensTable from '../features/api-tokens/ApiTokensTable';
import CreateApiTokenDialog from '../features/api-tokens/CreateApiTokenDialog';
import { useApi } from '../hooks/useApi';
import { useApiTokens } from '../hooks/useApiTokens';
import { useConfirm } from '../hooks/useConfirm';
import './users-page/UsersToolbar.scss';
import SymbolIcon from '@/components/symbols/SymbolIcon';

/** The signed-in user's own API tokens: long-lived bearer tokens for scripts
 * and map clients that act as the user on the REST API. Open to every user. */
export default function ApiTokensPage() {
  const api = useApi();
  const confirm = useConfirm();
  const {
    tokens,
    maxLifetimeSeconds,
    loginRequired,
    error: loadError,
    loading,
    reloadTokens,
  } = useApiTokens();

  const [dialogOpen, setDialogOpen] = useState(false);
  const [createdToken, setCreatedToken] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const onCreate = async (values: ApiTokenInput) => {
    try {
      const created = await api.createApiToken(values);
      setCreatedToken(created.token);
    } finally {
      // Also after a refusal: the sign-in may have become too old meanwhile.
      await reloadTokens();
    }
  };

  const onRevoke = async (token: ApiToken) => {
    const ok = await confirm({
      title: 'Revoke API token?',
      message: `Scripts and clients using “${token.name}” lose access immediately. This can't be undone.`,
      confirmLabel: 'Revoke',
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await api.deleteApiToken(token.id);
      await reloadTokens();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <Box sx={{ overflow: 'hidden', display: 'flex', flexDirection: 'column', gap: 2, flexGrow: 1 }}>
      <div className="users-toolbar">
        <Box>
          <Typography variant="h6">API tokens</Typography>
          <Typography variant="body2" color="text.secondary">
            {
              "Long-lived tokens for scripts and map clients that use the REST API. A token acts as you, with whatever permissions you have at the time, but it can't use admin pages or manage tokens. Send it as “Authorization: Bearer <token>” or append “?token=<token>” to a URL. Older tokens starting with “tsapi_” no longer work: create new ones."
            }
          </Typography>
        </Box>
        <Button
          variant="contained"
          startIcon={<SymbolIcon name="add" />}
          onClick={() => setDialogOpen(true)}
        >
          New token
        </Button>
      </div>
      <ErrorBanner message={error ?? loadError} />
      <ApiTokensTable tokens={tokens} loading={loading} onRevoke={(tok) => void onRevoke(tok)} />
      <CreateApiTokenDialog
        open={dialogOpen}
        maxLifetimeSeconds={maxLifetimeSeconds}
        loginRequired={loginRequired}
        onClose={() => setDialogOpen(false)}
        onSubmit={onCreate}
      />
      <ApiTokenSecretDialog token={createdToken} onClose={() => setCreatedToken(null)} />
    </Box>
  );
}
