import { type FormEvent, useState } from 'react';
import { Button, MenuItem, Stack, TextField } from '@mui/material';
import type { ApiTokenInput } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import SsoRequiredNotice from '../../components/SsoRequiredNotice';
import {
  DEFAULT_TOKEN_LIFETIME,
  TOKEN_LIFETIMES,
  type TokenLifetime,
  allowedLifetimes,
  lifetimeLabel,
  tokenExpiresAt,
} from '../../lib/tokenLifetime';
import './CreateApiTokenDialog.scss';

/** Mounted by the modal only while it is open, so it starts fresh each time. */
function CreateApiTokenForm({
  maxLifetimeSeconds,
  onClose,
  onSubmit,
}: {
  maxLifetimeSeconds: number | null;
  onClose: () => void;
  onSubmit: (values: ApiTokenInput) => Promise<void>;
}) {
  const [name, setName] = useState('');
  const [lifetime, setLifetime] = useState<TokenLifetime>(DEFAULT_TOKEN_LIFETIME);
  const lifetimes = allowedLifetimes(TOKEN_LIFETIMES, maxLifetimeSeconds);
  const selected = lifetimes.includes(lifetime) ? lifetime : 0;
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit({ name: name.trim(), expiresAt: tokenExpiresAt(selected) });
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
        label="Name"
        size="small"
        required
        autoFocus
        placeholder="e.g. QGIS on my laptop"
        value={name}
        onChange={(e) => setName(e.target.value)}
        slotProps={{ htmlInput: { maxLength: 100 } }}
      />
      <TextField
        select
        label="Expires"
        size="small"
        value={selected}
        onChange={(e) => setLifetime(Number(e.target.value) as TokenLifetime)}
      >
        {lifetimes.map((days) => (
          <MenuItem key={days} value={days}>
            {lifetimeLabel(days, maxLifetimeSeconds)}
          </MenuItem>
        ))}
      </TextField>
      <Stack direction="row" spacing={1} className="create-api-token-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          Cancel
        </Button>
        <Button type="submit" variant="contained" disabled={submitting || !name.trim()}>
          Create
        </Button>
      </Stack>
    </Stack>
  );
}

export default function CreateApiTokenDialog({
  open,
  maxLifetimeSeconds,
  loginRequired,
  onClose,
  onSubmit,
}: {
  open: boolean;
  maxLifetimeSeconds: number | null;
  /** The server wants a more recent sign-in before it creates a token. */
  loginRequired: boolean;
  onClose: () => void;
  onSubmit: (values: ApiTokenInput) => Promise<void>;
}) {
  return (
    <Modal open={open} title="New API token" onClose={onClose}>
      {loginRequired ? (
        <SsoRequiredNotice reason="recent" />
      ) : (
        <CreateApiTokenForm
          maxLifetimeSeconds={maxLifetimeSeconds}
          onClose={onClose}
          onSubmit={onSubmit}
        />
      )}
    </Modal>
  );
}
