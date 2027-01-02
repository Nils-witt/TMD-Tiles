import { type FormEvent, useState } from 'react';
import { Button, MenuItem, Stack, TextField } from '@mui/material';
import type { McpTokenGrants } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import SsoRequiredNotice from '../../components/SsoRequiredNotice';
import { NO_GRANTS, grantsToScopes } from '../../lib/mcpTokenGrants';
import {
  DEFAULT_TOKEN_LIFETIME,
  TOKEN_LIFETIMES,
  type TokenLifetime,
  allowedLifetimes,
  lifetimeLabel,
  tokenExpiresAt,
} from '../../lib/tokenLifetime';
import McpTokenGrantFields from './McpTokenGrantFields';
import './CreateMcpTokenDialog.scss';

export interface McpTokenFormValues {
  name: string;
  /** ISO timestamp, or null for as long as the server allows. */
  expiresAt: string | null;
  grants: McpTokenGrants;
}

/** Mounted by the modal only while it is open, so it starts fresh each time. */
function CreateMcpTokenForm({
  maxLifetimeSeconds,
  onClose,
  onSubmit,
}: {
  maxLifetimeSeconds: number | null;
  onClose: () => void;
  onSubmit: (values: McpTokenFormValues) => Promise<void>;
}) {
  const [name, setName] = useState('');
  const [lifetime, setLifetime] = useState<TokenLifetime>(DEFAULT_TOKEN_LIFETIME);
  const [grants, setGrants] = useState<McpTokenGrants>(NO_GRANTS);
  const lifetimes = allowedLifetimes(TOKEN_LIFETIMES, maxLifetimeSeconds);
  const selected = lifetimes.includes(lifetime) ? lifetime : 0;
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit({ name: name.trim(), expiresAt: tokenExpiresAt(selected), grants });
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
        label="Name"
        size="small"
        required
        autoFocus
        placeholder="e.g. Claude on my laptop"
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
      <McpTokenGrantFields value={grants} onChange={setGrants} />
      <Stack direction="row" spacing={1} className="create-mcp-token-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          Cancel
        </Button>
        <Button
          type="submit"
          variant="contained"
          // The server refuses a token without a single scope.
          disabled={submitting || !name.trim() || grantsToScopes(grants).length === 0}
        >
          Create
        </Button>
      </Stack>
    </Stack>
  );
}

export default function CreateMcpTokenDialog({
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
  onSubmit: (values: McpTokenFormValues) => Promise<void>;
}) {
  return (
    <Modal open={open} title="New MCP token" onClose={onClose}>
      {loginRequired ? (
        <SsoRequiredNotice reason="recent" />
      ) : (
        <CreateMcpTokenForm
          maxLifetimeSeconds={maxLifetimeSeconds}
          onClose={onClose}
          onSubmit={onSubmit}
        />
      )}
    </Modal>
  );
}
