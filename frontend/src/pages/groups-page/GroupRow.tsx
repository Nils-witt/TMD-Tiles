import { useState } from 'react';
import { Button, Checkbox, Stack, TableCell, TableRow, TextField } from '@mui/material';
import { useApi } from '../../hooks/useApi';
import type { Group } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import { useConfirm } from '../../hooks/useConfirm';
import { fmtDate } from '../../lib/format';
import { PERM_LABELS } from '../../lib/permissions';
import type { GroupPermState } from './groupPerms';
import './GroupRow.scss';

export default function GroupRow({ g, onReload }: { g: Group; onReload: () => void }) {
  const api = useApi();
  const confirm = useConfirm();
  const [name, setName] = useState(g.name);
  const [ldapGroupDn, setLdapGroupDn] = useState(g.ldapGroupDn ?? '');
  const [oidcGroupClaim, setOidcGroupClaim] = useState(g.oidcGroupClaim ?? '');
  const [perms, setPerms] = useState<GroupPermState>(g);
  const [error, setError] = useState<string | null>(null);

  const save = async () => {
    setError(null);
    try {
      await api.updateGroup(g.id, { name, ldapGroupDn, oidcGroupClaim, ...perms });
      await onReload();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const remove = async () => {
    const ok = await confirm({
      title: 'Delete group',
      message: `Delete group "${g.name}"?`,
      confirmLabel: 'Delete',
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await api.deleteGroup(g.id);
      await onReload();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const cb = (key: keyof GroupPermState) => (
    <Checkbox
      checked={perms[key]}
      slotProps={{ input: { 'aria-label': `${g.name}: ${PERM_LABELS[key]}` } }}
      onChange={(e) => setPerms((p) => ({ ...p, [key]: e.target.checked }))}
    />
  );

  return (
    <TableRow>
      <TableCell>
        <TextField
          size="small"
          value={name}
          slotProps={{ htmlInput: { 'aria-label': `Name of group ${g.name}` } }}
          onChange={(e) => setName(e.target.value)}
        />
        <ErrorBanner message={error} />
      </TableCell>
      <TableCell align="center" padding="checkbox">
        {cb('canCreate')}
      </TableCell>
      <TableCell align="center" padding="checkbox">
        {cb('canEdit')}
      </TableCell>
      <TableCell align="center" padding="checkbox">
        {cb('canDelete')}
      </TableCell>
      <TableCell align="center" padding="checkbox">
        {cb('canEditGeoObjects')}
      </TableCell>
      <TableCell align="center" padding="checkbox">
        {cb('canDeleteGeoObjects')}
      </TableCell>
      <TableCell align="center" padding="checkbox">
        {cb('canViewAll')}
      </TableCell>
      <TableCell align="center" padding="checkbox">
        {cb('canViewAllVersions')}
      </TableCell>
      <TableCell align="center" padding="checkbox">
        {cb('isAdmin')}
      </TableCell>
      <TableCell>
        <TextField
          size="small"
          value={ldapGroupDn}
          placeholder="not linked"
          slotProps={{ htmlInput: { 'aria-label': `LDAP group DN of ${g.name}` } }}
          onChange={(e) => setLdapGroupDn(e.target.value)}
        />
      </TableCell>
      <TableCell>
        <TextField
          size="small"
          value={oidcGroupClaim}
          placeholder="not linked"
          slotProps={{ htmlInput: { 'aria-label': `OIDC groups claim value of ${g.name}` } }}
          onChange={(e) => setOidcGroupClaim(e.target.value)}
        />
      </TableCell>
      <TableCell>{fmtDate(g.createdAt)}</TableCell>
      <TableCell className="group-row__actions">
        <Stack direction="row" spacing={1}>
          <Button size="small" onClick={save}>
            Save
          </Button>
          <Button size="small" color="error" onClick={remove}>
            Delete
          </Button>
        </Stack>
      </TableCell>
    </TableRow>
  );
}
