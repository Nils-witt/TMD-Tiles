import { useState } from 'react';
import { Button, Stack, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { ApiToken, ApiTokenInput } from '../../../api/types';
import ErrorBanner from '../../../components/ErrorBanner';
import Modal from '../../../components/Modal';
import ApiTokenSecretDialog from '../../api-tokens/ApiTokenSecretDialog';
import ApiTokensTable from '../../api-tokens/ApiTokensTable';
import CreateApiTokenDialog from '../../api-tokens/CreateApiTokenDialog';
import { useApi } from '../../../hooks/useApi';
import { useServiceAccountTokens } from '../../../hooks/useApiTokens';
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
  const { t } = useTranslation();
  const api = useApi();
  const confirm = useConfirm();
  const { tokens, error: loadError, loading, reloadTokens } = useServiceAccountTokens(name);

  const [createOpen, setCreateOpen] = useState(false);
  const [createdToken, setCreatedToken] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const onCreate = async (values: ApiTokenInput) => {
    if (!name) return;
    const created = await api.createServiceAccountToken(name, values);
    setCreatedToken(created.token);
    await reloadTokens();
  };

  const onRevoke = async (token: ApiToken) => {
    if (!name) return;
    const ok = await confirm({
      title: t('apiTokens.revokeTitle'),
      message: t('apiTokens.revokeMessage', { name: token.name }),
      confirmLabel: t('mcpTokens.revoke'),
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
        title={name ? t('apiTokens.modalTitle', { name }) : t('apiTokens.modalTitleDefault')}
        onClose={onClose}
        headerExtra={
          <Button
            size="small"
            variant="contained"
            startIcon={<SymbolIcon name="add" />}
            onClick={() => setCreateOpen(true)}
          >
            {t('apiTokens.newToken')}
          </Button>
        }
      >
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
            {t('apiTokens.modalNote', { name: SERVICE_ACCOUNT_PREFIX + (name ?? '') })}
          </Typography>
        </Stack>
      </Modal>
      <CreateApiTokenDialog
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        onSubmit={onCreate}
      />
      <ApiTokenSecretDialog token={createdToken} onClose={() => setCreatedToken(null)} />
    </>
  );
}
