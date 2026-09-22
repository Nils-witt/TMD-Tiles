import { type FormEvent, useState } from 'react';
import { Button, Stack, TextField, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { AccountPermissions, Group } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import PermissionFields from '../../components/PermissionFields';
import { pickPerms } from '../../lib/permissions';
import { defaultPerms } from './groupPerms';
import './GroupDialog.scss';

export interface GroupFormValues {
  name: string;
  ldapGroupDn: string;
  oidcGroupClaim: string;
  perms: AccountPermissions;
}

/** Mounted by the modal only while it is open, so it starts fresh each time. */
function GroupForm({
  group,
  onClose,
  onSubmit,
}: {
  group: Group | null;
  onClose: () => void;
  onSubmit: (values: GroupFormValues) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState(group?.name ?? '');
  const [ldapGroupDn, setLdapGroupDn] = useState(group?.ldapGroupDn ?? '');
  const [oidcGroupClaim, setOidcGroupClaim] = useState(group?.oidcGroupClaim ?? '');
  const [perms, setPerms] = useState<AccountPermissions>(group ? pickPerms(group) : defaultPerms);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit({ name: name.trim(), ldapGroupDn, oidcGroupClaim, perms });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setSubmitting(false);
    }
  };

  return (
    <Stack component="form" spacing={3} className="group-dialog__form" onSubmit={handleSubmit}>
      <ErrorBanner message={error} />
      <Typography variant="body2" color="text.secondary">
        {t('groupDialog.membershipNote')}
      </Typography>
      <TextField
        label={t('common.name')}
        size="small"
        required
        autoFocus
        value={name}
        onChange={(e) => setName(e.target.value)}
      />
      <TextField
        label={t('groupDialog.ldapGroupDnLabel')}
        size="small"
        placeholder="cn=editors,ou=groups,dc=example,dc=com"
        value={ldapGroupDn}
        onChange={(e) => setLdapGroupDn(e.target.value)}
      />
      <TextField
        label={t('groupDialog.oidcGroupClaimLabel')}
        size="small"
        placeholder={t('groupDialog.oidcGroupClaimPlaceholder')}
        value={oidcGroupClaim}
        onChange={(e) => setOidcGroupClaim(e.target.value)}
      />
      <PermissionFields value={perms} onChange={setPerms} />
      <Stack direction="row" spacing={1} className="group-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" variant="contained" disabled={submitting}>
          {group ? t('common.save') : t('common.create')}
        </Button>
      </Stack>
    </Stack>
  );
}

/** Creates a group (`group` is null) or edits an existing one. */
export default function GroupDialog({
  open,
  group,
  onClose,
  onSubmit,
}: {
  open: boolean;
  group: Group | null;
  onClose: () => void;
  onSubmit: (values: GroupFormValues) => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <Modal
      open={open}
      title={group ? t('groupDialog.editTitle', { name: group.name }) : t('groupDialog.newTitle')}
      onClose={onClose}
    >
      <GroupForm group={group} onClose={onClose} onSubmit={onSubmit} />
    </Modal>
  );
}
