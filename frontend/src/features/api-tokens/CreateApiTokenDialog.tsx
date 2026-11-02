import { type FormEvent, useState } from 'react';
import { Button, MenuItem, Stack, TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { ApiTokenInput } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import {
  DEFAULT_TOKEN_LIFETIME,
  TOKEN_LIFETIMES,
  type TokenLifetime,
  tokenExpiresAt,
} from '../../lib/tokenLifetime';
import './CreateApiTokenDialog.scss';

/** Mounted by the modal only while it is open, so it starts fresh each time. */
function CreateApiTokenForm({
  onClose,
  onSubmit,
}: {
  onClose: () => void;
  onSubmit: (values: ApiTokenInput) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState('');
  const [lifetime, setLifetime] = useState<TokenLifetime>(DEFAULT_TOKEN_LIFETIME);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit({ name: name.trim(), expiresAt: tokenExpiresAt(lifetime) });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setSubmitting(false);
    }
  };

  return (
    <Stack
      component="form"
      spacing={3}
      className="create-api-token-dialog__form"
      onSubmit={handleSubmit}
    >
      <ErrorBanner message={error} />
      <TextField
        label={t('common.name')}
        size="small"
        required
        autoFocus
        placeholder={t('apiTokens.namePlaceholder')}
        value={name}
        onChange={(e) => setName(e.target.value)}
        slotProps={{ htmlInput: { maxLength: 100 } }}
      />
      <TextField
        select
        label={t('mcpTokens.expiresLabel')}
        size="small"
        value={lifetime}
        onChange={(e) => setLifetime(Number(e.target.value) as TokenLifetime)}
      >
        {TOKEN_LIFETIMES.map((days) => (
          <MenuItem key={days} value={days}>
            {days === 0
              ? t('mcpTokens.lifetimeNever')
              : t('mcpTokens.lifetimeDays', { count: days })}
          </MenuItem>
        ))}
      </TextField>
      <Stack direction="row" spacing={1} className="create-api-token-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" variant="contained" disabled={submitting || !name.trim()}>
          {t('common.create')}
        </Button>
      </Stack>
    </Stack>
  );
}

export default function CreateApiTokenDialog({
  open,
  onClose,
  onSubmit,
}: {
  open: boolean;
  onClose: () => void;
  onSubmit: (values: ApiTokenInput) => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <Modal open={open} title={t('apiTokens.newTitle')} onClose={onClose}>
      <CreateApiTokenForm onClose={onClose} onSubmit={onSubmit} />
    </Modal>
  );
}
