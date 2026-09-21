import { type FormEvent, useState } from 'react';
import { Button, Stack, TextField, Typography } from '@mui/material';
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
        Membership is never assigned here — it's fully derived from each member's LDAP{' '}
        <code>memberOf</code> or OIDC <code>groups</code> claim on every login. Set the LDAP group
        DN and/or the OIDC groups claim value to link this group to a directory or identity-provider
        group; leave either blank if this group isn't sourced from that provider.
      </Typography>
      <TextField
        label="Name"
        size="small"
        required
        autoFocus
        value={name}
        onChange={(e) => setName(e.target.value)}
      />
      <TextField
        label="LDAP group DN (optional)"
        size="small"
        placeholder="cn=editors,ou=groups,dc=example,dc=com"
        value={ldapGroupDn}
        onChange={(e) => setLdapGroupDn(e.target.value)}
      />
      <TextField
        label="OIDC groups claim value (optional)"
        size="small"
        placeholder="e.g. editors"
        value={oidcGroupClaim}
        onChange={(e) => setOidcGroupClaim(e.target.value)}
      />
      <PermissionFields value={perms} onChange={setPerms} />
      <Stack direction="row" spacing={1} className="group-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          Cancel
        </Button>
        <Button type="submit" variant="contained" disabled={submitting}>
          {group ? 'Save' : 'Create'}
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
  return (
    <Modal open={open} title={group ? `Edit ${group.name}` : 'New group'} onClose={onClose}>
      <GroupForm group={group} onClose={onClose} onSubmit={onSubmit} />
    </Modal>
  );
}
