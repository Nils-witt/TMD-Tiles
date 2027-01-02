import { useState } from 'react';
import { Box, Button, Typography } from '@mui/material';
import type { McpToken } from '../api/types';
import ErrorBanner from '../components/ErrorBanner';
import { useApi } from '../hooks/useApi';
import { useConfirm } from '../hooks/useConfirm';
import { useMcpTokens } from '../hooks/useMcpTokens';
import CreateMcpTokenDialog, {
  type McpTokenFormValues,
} from './mcp-tokens-page/CreateMcpTokenDialog';
import McpTokenSecretDialog from './mcp-tokens-page/McpTokenSecretDialog';
import McpTokensTable from './mcp-tokens-page/McpTokensTable';
import './users-page/UsersToolbar.scss';
import SymbolIcon from '@/components/symbols/SymbolIcon';

/** The signed-in user's own MCP tokens: long-lived bearer tokens for AI agents
 * that only work on the /mcp endpoint, within the grants chosen when each one is
 * created. Open to every user. */
export default function McpTokensPage() {
  const api = useApi();
  const confirm = useConfirm();
  const {
    tokens,
    maxLifetimeSeconds,
    loginRequired,
    error: loadError,
    loading,
    reloadTokens,
  } = useMcpTokens();

  const [dialogOpen, setDialogOpen] = useState(false);
  const [createdToken, setCreatedToken] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const onCreate = async (values: McpTokenFormValues) => {
    try {
      const created = await api.createMcpToken(values);
      setCreatedToken(created.token);
    } finally {
      // Also after a refusal: the sign-in may have become too old meanwhile.
      await reloadTokens();
    }
  };

  const onRevoke = async (token: McpToken) => {
    const ok = await confirm({
      title: 'Revoke MCP token?',
      message: `Agents using “${token.name}” lose access immediately. This can't be undone.`,
      confirmLabel: 'Revoke',
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await api.deleteMcpToken(token.id);
      await reloadTokens();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <Box sx={{ overflow: 'hidden', display: 'flex', flexDirection: 'column', gap: 2, flexGrow: 1 }}>
      <div className="users-toolbar">
        <Box>
          <Typography variant="h6">MCP tokens</Typography>
          <Typography variant="body2" color="text.secondary">
            Long-lived tokens that let AI agents work with your maps through the MCP endpoint
            (/mcp). A token acts as you, but only within the access you grant it when you create it:
            by default it can't read or change anything. Its access can't be changed later. Older
            tokens starting with “tsmcp_” no longer work: create new ones.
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
      <McpTokensTable tokens={tokens} loading={loading} onRevoke={(tok) => void onRevoke(tok)} />
      <CreateMcpTokenDialog
        open={dialogOpen}
        maxLifetimeSeconds={maxLifetimeSeconds}
        loginRequired={loginRequired}
        onClose={() => setDialogOpen(false)}
        onSubmit={onCreate}
      />
      <McpTokenSecretDialog token={createdToken} onClose={() => setCreatedToken(null)} />
    </Box>
  );
}
