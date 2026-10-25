import { type FormEvent, useState } from 'react';
import { Button, Stack } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { AccountPermissions, User } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import PermissionFields from '../../components/PermissionFields';
import { pickPerms } from '../../lib/permissions';
import './UserDialog.scss';

/** Mounted by the modal only while it is open, so it starts fresh each time. */
function UserForm({
  user,
  onClose,
  onSubmit,
}: {
  user: User;
  onClose: () => void;
  onSubmit: (perms: AccountPermissions) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [perms, setPerms] = useState<AccountPermissions>(() => pickPerms(user));
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit(perms);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setSubmitting(false);
    }
  };

  return (
    <Stack component="form" spacing={3} className="user-dialog__form" onSubmit={handleSubmit}>
      <ErrorBanner message={error} />
      <PermissionFields value={perms} onChange={setPerms} />
      <Stack direction="row" spacing={1} className="user-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" variant="contained" disabled={submitting}>
          {t('common.save')}
        </Button>
      </Stack>
    </Stack>
  );
}

/** Edits an existing user's permissions. Accounts are created by their first
 * OIDC login, never here. */
export default function UserDialog({
  open,
  user,
  onClose,
  onSubmit,
}: {
  open: boolean;
  user: User | null;
  onClose: () => void;
  onSubmit: (perms: AccountPermissions) => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <Modal
      open={open && user != null}
      title={user ? t('userDialog.editTitle', { name: user.username }) : ''}
      onClose={onClose}
    >
      {user && <UserForm user={user} onClose={onClose} onSubmit={onSubmit} />}
    </Modal>
  );
}
