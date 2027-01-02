import { useState } from 'react';
import { Button, Stack, Typography } from '@mui/material';
import type { ApiToken, ApiTokenInput } from '../../../api/types';
import ErrorBanner from '../../../components/ErrorBanner';
import Modal from '../../../components/Modal';
import ApiTokenSecretDialog from '../../api-tokens/ApiTokenSecretDialog';
import ApiTokensTable from '../../api-tokens/ApiTokensTable';
import CreateApiTokenDialog from '../../api-tokens/CreateApiTokenDialog';
import SsoRequiredNotice from '../../../components/SsoRequiredNotice';
import { useApi } from '../../../hooks/useApi';
import { useServiceAccountTokens } from '../../../hooks/useApiTokens';
import { useAuth } from '../../../hooks/useAuth';
import { useConfirm } from '../../../hooks/useConfirm';
import './ServiceAccountTokensModal.scss';
import SymbolIcon from '@/components/symbols/SymbolIcon';

/** The account name prefix of service accounts ("service:<name>"). */
export const SERVICE_ACCOUNT_PREFIX = 'service:';

/** Lets an admin (a member of the admin group) see, issue and revoke the API
 * tokens of the service account `name`. Its account is created on first use,
 * without permissions; a token acts as it. */
export default function ServiceAccountTokensModal({
  name,
  onClose,
}: {
  name: string | null;
  onClose: () => void;
}) {
  const api = useApi();
  const confirm = useConfirm();
  // The server refuses token management to a client certificate.
  const needsSso = useAuth().method === 'certificate';
  const {
    tokens,
    maxLifetimeSeconds,
    loginRequired,
    error: loadError,
    loading,
    reloadTokens,
  } = useServiceAccountTokens(needsSso ? null : name);

  const [createOpen, setCreateOpen] = useState(false);
  const [createdToken, setCreatedToken] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const onCreate = async (values: ApiTokenInput) => {
    if (!name) return;
    try {
      const created = await api.createServiceAccountToken(name, values);
      setCreatedToken(created.token);
    } finally {
      // Also after a refusal: the sign-in may have become too old meanwhile.
      await reloadTokens();
    }
  };

  const onRevoke = async (token: ApiToken) => {
    if (!name) return;
    const ok = await confirm({
      title: 'Revoke API token?',
      message: `Scripts and clients using “${token.name}” lose access immediately. This can't be undone.`,
      confirmLabel: 'Revoke',
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await api.deleteServiceAccountToken(name, token.id);
      await reloadTokens();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <Modal
        open={!!name}
        title={name ? `Tokens of service account ${name}` : 'Service account tokens'}
        onClose={onClose}
        headerExtra={
          needsSso ? undefined : (
            <Button
              size="small"
              variant="contained"
              startIcon={<SymbolIcon name="add" />}
              onClick={() => setCreateOpen(true)}
            >
              New token
            </Button>
          )
        }
      >
        {needsSso ? (
          <SsoRequiredNotice />
        ) : (
          <Stack spacing={2}>
            <ErrorBanner message={error ?? loadError} />
            <ApiTokensTable
              tokens={tokens}
              loading={loading}
              onRevoke={(tok) => void onRevoke(tok)}
            />
            <Typography
              variant="body2"
              color="text.secondary"
              className="service-account-tokens-modal__note"
            >
              {`A token you create here acts as the account ${SERVICE_ACCOUNT_PREFIX + (name ?? '')}, which starts without permissions: grant it some on the users page like any other account. It is shown only to you, once.`}
            </Typography>
          </Stack>
        )}
      </Modal>
      <CreateApiTokenDialog
        open={createOpen}
        maxLifetimeSeconds={maxLifetimeSeconds}
        loginRequired={loginRequired}
        onClose={() => setCreateOpen(false)}
        onSubmit={onCreate}
      />
      <ApiTokenSecretDialog token={createdToken} onClose={() => setCreatedToken(null)} />
    </>
  );
}
