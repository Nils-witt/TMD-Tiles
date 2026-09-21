import { useState } from 'react';
import { Button, Checkbox, Stack, TableCell, TableRow, TextField } from '@mui/material';
import { useApi } from '../../hooks/useApi';
import type { User } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import { useConfirm } from '../../hooks/useConfirm';
import { fmtDate } from '../../lib/format';
import { PERM_LABELS } from '../../lib/permissions';
import type { UserPermState } from './userPerms';
import './UserRow.scss';

export default function UserRow({
  u,
  self,
  onReload,
  onOpenApiKeys,
}: {
  u: User;
  self: boolean;
  onReload: () => void;
  onOpenApiKeys: () => void;
}) {
  const api = useApi();
  const confirm = useConfirm();
  const [perms, setPerms] = useState<UserPermState>(u);
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);

  const save = async () => {
    setError(null);
    try {
      await api.updateUser(u.username, { ...perms, password });
      await onReload();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const remove = async () => {
    const ok = await confirm({
      title: 'Delete user',
      message: `Delete user "${u.username}"?`,
      confirmLabel: 'Delete',
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await api.deleteUser(u.username);
      await onReload();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const cb = (key: keyof UserPermState) => (
    <Checkbox
      checked={perms[key]}
      slotProps={{ input: { 'aria-label': `${u.username}: ${PERM_LABELS[key]}` } }}
      onChange={(e) => setPerms((p) => ({ ...p, [key]: e.target.checked }))}
    />
  );

  return (
    <TableRow>
      <TableCell>
        {u.username}
        {self ? ' (you)' : ''}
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
          type="password"
          size="small"
          className="user-row__password-field"
          placeholder="leave blank to keep"
          slotProps={{ htmlInput: { 'aria-label': `New password for ${u.username}` } }}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
      </TableCell>
      <TableCell>{fmtDate(u.createdAt)}</TableCell>
      <TableCell className="user-row__actions">
        <Stack direction="row" spacing={1} useFlexGap className="user-row__action-buttons">
          <Button size="small" onClick={save}>
            Save
          </Button>
          <Button size="small" onClick={onOpenApiKeys}>
            API keys
          </Button>
          <Button
            size="small"
            color="error"
            disabled={self}
            title={self ? "You can't delete your own account" : undefined}
            onClick={remove}
          >
            Delete
          </Button>
        </Stack>
      </TableCell>
    </TableRow>
  );
}
