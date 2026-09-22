import { type FormEvent, useState } from 'react';
import { Button, Stack, TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { AccountPermissions, User } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import PermissionFields from '../../components/PermissionFields';
import { pickPerms } from '../../lib/permissions';
import { defaultCreatePerms } from './userPerms';
import './UserDialog.scss';

export interface UserFormValues {
  username: string;
  /** Empty when editing means "keep the current password". */
  password: string;
  perms: AccountPermissions;
}

/** Mounted by the modal only while it is open, so it starts fresh each time. */
function UserForm({
  user,
  onClose,
  onSubmit,
}: {
  user: User | null;
  onClose: () => void;
  onSubmit: (values: UserFormValues) => Promise<void>;
}) {
  const { t } = useTranslation();
  const editing = user != null;
  const [username, setUsername] = useState(user?.username ?? '');
  const [password, setPassword] = useState('');
  const [perms, setPerms] = useState<AccountPermissions>(
    user ? pickPerms(user) : defaultCreatePerms,
  );
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit({ username: username.trim(), password, perms });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setSubmitting(false);
    }
  };

  return (
    <Stack component="form" spacing={3} className="user-dialog__form" onSubmit={handleSubmit}>
      <ErrorBanner message={error} />
      <Stack direction="row" spacing={2} useFlexGap className="user-dialog__credentials">
        <TextField
          label={t('login.usernameLabel')}
          size="small"
          required
          disabled={editing}
          autoFocus={!editing}
          value={username}
          onChange={(e) => setUsername(e.target.value)}
        />
        <TextField
          label={editing ? t('userDialog.newPasswordLabel') : t('login.passwordLabel')}
          type="password"
          size="small"
          required={!editing}
          autoFocus={editing}
          autoComplete="new-password"
          helperText={editing ? t('userDialog.leaveBlankHint') : undefined}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
      </Stack>
      <PermissionFields value={perms} onChange={setPerms} />
      <Stack direction="row" spacing={1} className="user-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" variant="contained" disabled={submitting}>
          {editing ? t('common.save') : t('common.create')}
        </Button>
      </Stack>
    </Stack>
  );
}

/** Creates a user (`user` is null) or edits an existing one's permissions and password. */
export default function UserDialog({
  open,
  user,
  onClose,
  onSubmit,
}: {
  open: boolean;
  user: User | null;
  onClose: () => void;
  onSubmit: (values: UserFormValues) => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <Modal
      open={open}
      title={user ? t('userDialog.editTitle', { name: user.username }) : t('userDialog.newTitle')}
      onClose={onClose}
    >
      <UserForm user={user} onClose={onClose} onSubmit={onSubmit} />
    </Modal>
  );
}
