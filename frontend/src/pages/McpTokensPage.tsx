import { useState } from 'react';
import { Box, Button, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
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
  const { t } = useTranslation();
  const api = useApi();
  const confirm = useConfirm();
  const { tokens, error: loadError, loading, reloadTokens } = useMcpTokens();

  const [dialogOpen, setDialogOpen] = useState(false);
  const [createdToken, setCreatedToken] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const onCreate = async (values: McpTokenFormValues) => {
    const created = await api.createMcpToken(values);
    setCreatedToken(created.token);
    await reloadTokens();
  };

  const onRevoke = async (token: McpToken) => {
    const ok = await confirm({
      title: t('mcpTokens.revokeTitle'),
      message: t('mcpTokens.revokeMessage', { name: token.name }),
      confirmLabel: t('mcpTokens.revoke'),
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
          <Typography variant="h6">{t('mcpTokens.title')}</Typography>
          <Typography variant="body2" color="text.secondary">
            {t('mcpTokens.intro')}
          </Typography>
        </Box>
        <Button
          variant="contained"
          startIcon={<SymbolIcon name="add" />}
          onClick={() => setDialogOpen(true)}
        >
          {t('mcpTokens.newToken')}
        </Button>
      </div>
      <ErrorBanner message={error ?? loadError} />
      <McpTokensTable tokens={tokens} loading={loading} onRevoke={(tok) => void onRevoke(tok)} />
      <CreateMcpTokenDialog
        open={dialogOpen}
        onClose={() => setDialogOpen(false)}
        onSubmit={onCreate}
      />
      <McpTokenSecretDialog token={createdToken} onClose={() => setCreatedToken(null)} />
    </Box>
  );
}
