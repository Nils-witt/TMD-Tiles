import { useMemo, useState } from 'react';
import { Box, Button, TextField } from '@mui/material';
import PersonAddIcon from '@mui/icons-material/PersonAdd';
import type { User } from '../api/types';
import ErrorBanner from '../components/ErrorBanner';
import ApiKeysModal from '../features/users/api-keys-modal/ApiKeysModal';
import { useApi } from '../hooks/useApi';
import { useAuth } from '../hooks/useAuth';
import { useConfirm } from '../hooks/useConfirm';
import { useUsers } from '../hooks/useUsers';
import type { SortDirection } from '../lib/sort';
import UserDialog, { type UserFormValues } from './users-page/UserDialog';
import UsersListCard from './users-page/UsersListCard';
import { filterUsers, sortUsers, type UserSortKey } from './users-page/userSort';
import './users-page/UsersToolbar.scss';

export default function UsersPage() {
  const api = useApi();
  const confirm = useConfirm();
  const { users, reloadUsers } = useUsers();
  const { username: currentUsername } = useAuth();

  const [search, setSearch] = useState('');
  const [sortKey, setSortKey] = useState<UserSortKey>('username');
  const [sortDirection, setSortDirection] = useState<SortDirection>('asc');
  // The edited user stays set while the dialog closes, so its form doesn't
  // flip to "new user" during the exit animation.
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingUser, setEditingUser] = useState<User | null>(null);
  const [apiKeysUser, setApiKeysUser] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const visibleUsers = useMemo(
    () => sortUsers(filterUsers(users, search), sortKey, sortDirection),
    [users, search, sortKey, sortDirection],
  );

  const onSort = (key: UserSortKey) => {
    if (key === sortKey) {
      setSortDirection((d) => (d === 'asc' ? 'desc' : 'asc'));
    } else {
      setSortKey(key);
      // Newest first is the useful default for dates.
      setSortDirection(key === 'createdAt' ? 'desc' : 'asc');
    }
  };

  const openDialog = (user: User | null) => {
    setEditingUser(user);
    setDialogOpen(true);
  };

  const onSubmit = async ({ username, password, perms }: UserFormValues) => {
    if (editingUser) {
      await api.updateUser(editingUser.username, { ...perms, password });
    } else {
      await api.createUser({ username, password, ...perms });
    }
    await reloadUsers();
  };

  const onDelete = async (u: User) => {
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
      await reloadUsers();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <Box>
      <div className="users-toolbar">
        <TextField
          label="Search users"
          size="small"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <Button variant="contained" startIcon={<PersonAddIcon />} onClick={() => openDialog(null)}>
          New user
        </Button>
      </div>
      <ErrorBanner message={error} />
      <UsersListCard
        users={visibleUsers}
        currentUsername={currentUsername}
        sortKey={sortKey}
        sortDirection={sortDirection}
        onSort={onSort}
        onEdit={openDialog}
        onOpenApiKeys={(u) => setApiKeysUser(u.username)}
        onDelete={(u) => void onDelete(u)}
      />
      <UserDialog
        open={dialogOpen}
        user={editingUser}
        onClose={() => setDialogOpen(false)}
        onSubmit={onSubmit}
      />
      <ApiKeysModal username={apiKeysUser} onClose={() => setApiKeysUser(null)} />
    </Box>
  );
}
