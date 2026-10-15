import { type FormEvent, useState } from 'react';
import { Button, MenuItem, Stack, TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { McpTokenGrants } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import { NO_GRANTS } from '../../lib/mcpTokenGrants';
import McpTokenGrantFields from './McpTokenGrantFields';
import './CreateMcpTokenDialog.scss';

/** Lifetimes offered for a new token, in days; 0 means "until revoked". */
const LIFETIMES = [30, 90, 365, 0] as const;
type Lifetime = (typeof LIFETIMES)[number];

const DAY_MS = 24 * 60 * 60 * 1000;

export interface McpTokenFormValues {
  name: string;
  /** ISO timestamp, or null for a token that never expires. */
  expiresAt: string | null;
  grants: McpTokenGrants;
}

/** Mounted by the modal only while it is open, so it starts fresh each time. */
function CreateMcpTokenForm({
  onClose,
  onSubmit,
}: {
  onClose: () => void;
  onSubmit: (values: McpTokenFormValues) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState('');
  const [lifetime, setLifetime] = useState<Lifetime>(365);
  const [grants, setGrants] = useState<McpTokenGrants>(NO_GRANTS);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const expiresAt =
        lifetime === 0 ? null : new Date(Date.now() + lifetime * DAY_MS).toISOString();
      await onSubmit({ name: name.trim(), expiresAt, grants });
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
      className="create-mcp-token-dialog__form"
      onSubmit={handleSubmit}
    >
      <ErrorBanner message={error} />
      <TextField
        label={t('common.name')}
        size="small"
        required
        autoFocus
        placeholder={t('mcpTokens.namePlaceholder')}
        value={name}
        onChange={(e) => setName(e.target.value)}
        slotProps={{ htmlInput: { maxLength: 100 } }}
      />
      <TextField
        select
        label={t('mcpTokens.expiresLabel')}
        size="small"
        value={lifetime}
        onChange={(e) => setLifetime(Number(e.target.value) as Lifetime)}
      >
        {LIFETIMES.map((days) => (
          <MenuItem key={days} value={days}>
            {days === 0
              ? t('mcpTokens.lifetimeNever')
              : t('mcpTokens.lifetimeDays', { count: days })}
          </MenuItem>
        ))}
      </TextField>
      <McpTokenGrantFields value={grants} onChange={setGrants} />
      <Stack direction="row" spacing={1} className="create-mcp-token-dialog__actions">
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

export default function CreateMcpTokenDialog({
  open,
  onClose,
  onSubmit,
}: {
  open: boolean;
  onClose: () => void;
  onSubmit: (values: McpTokenFormValues) => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <Modal open={open} title={t('mcpTokens.newTitle')} onClose={onClose}>
      <CreateMcpTokenForm onClose={onClose} onSubmit={onSubmit} />
    </Modal>
  );
}
