import { useState } from 'react';
import { Button, Stack, Typography } from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import { useTranslation } from 'react-i18next';
import type { ApiToken, ApiTokenInput } from '../../../api/types';
import ErrorBanner from '../../../components/ErrorBanner';
import Modal from '../../../components/Modal';
import ApiTokenSecretDialog from '../../api-tokens/ApiTokenSecretDialog';
import ApiTokensTable from '../../api-tokens/ApiTokensTable';
import CreateApiTokenDialog from '../../api-tokens/CreateApiTokenDialog';
import { useApi } from '../../../hooks/useApi';
import { useUserApiTokens } from '../../../hooks/useApiTokens';
import { useConfirm } from '../../../hooks/useConfirm';
import './ApiTokensModal.scss';

/** Lets an admin see, issue and revoke the API tokens of `username`. A token
 * issued here acts as that user and is shown only to the admin. */
export default function ApiTokensModal({
  username,
  onClose,
}: {
  username: string | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const confirm = useConfirm();
  const { tokens, error: loadError, loading, reloadTokens } = useUserApiTokens(username);

  const [createOpen, setCreateOpen] = useState(false);
  const [createdToken, setCreatedToken] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const onCreate = async (values: ApiTokenInput) => {
    if (!username) return;
    const created = await api.createUserApiToken(username, values);
    setCreatedToken(created.token);
    await reloadTokens();
  };

  const onRevoke = async (token: ApiToken) => {
    if (!username) return;
    const ok = await confirm({
      title: t('apiTokens.revokeTitle'),
      message: t('apiTokens.revokeMessage', { name: token.name }),
      confirmLabel: t('mcpTokens.revoke'),
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await api.deleteUserApiToken(username, token.id);
      await reloadTokens();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <Modal
        open={!!username}
        title={
          username ? t('apiTokens.modalTitle', { username }) : t('apiTokens.modalTitleDefault')
        }
        onClose={onClose}
        headerExtra={
          <Button
            size="small"
            variant="contained"
            startIcon={<AddIcon />}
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
          <Typography variant="body2" color="text.secondary" className="api-tokens-modal__note">
            {t('apiTokens.modalNote')}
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
