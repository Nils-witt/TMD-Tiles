import { useMemo, useState } from 'react';
import { Box, Button, TextField } from '@mui/material';
import DeleteIcon from '@mui/icons-material/Delete';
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
  const [selected, setSelected] = useState<Set<string>>(new Set());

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

  const toggleOne = (username: string, checked: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (checked) next.add(username);
      else next.delete(username);
      return next;
    });
  };

  const toggleAll = (checked: boolean) => {
    setSelected(
      checked
        ? new Set(visibleUsers.filter((u) => u.username !== currentUsername).map((u) => u.username))
        : new Set(),
    );
  };

  const onBulkDelete = async () => {
    const usernames = [...selected];
    if (usernames.length === 0) return;
    const ok = await confirm({
      title: 'Delete users',
      message: `Delete ${usernames.length} selected user${usernames.length === 1 ? '' : 's'}?`,
      confirmLabel: 'Delete',
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    const failed: string[] = [];
    for (const username of usernames) {
      try {
        await api.deleteUser(username);
      } catch {
        failed.push(username);
      }
    }
    setSelected(new Set());
    await reloadUsers();
    if (failed.length > 0) {
      setError(`Failed to delete: ${failed.join(', ')}`);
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
        <Box sx={{ display: 'flex', gap: 2 }}>
          {selected.size > 0 && (
            <Button
              variant="outlined"
              color="error"
              startIcon={<DeleteIcon />}
              onClick={() => void onBulkDelete()}
            >
              Delete {selected.size} selected
            </Button>
          )}
          <Button
            variant="contained"
            startIcon={<PersonAddIcon />}
            onClick={() => openDialog(null)}
          >
            New user
          </Button>
        </Box>
      </div>
      <ErrorBanner message={error} />
      <UsersListCard
        users={visibleUsers}
        currentUsername={currentUsername}
        selected={selected}
        onToggleOne={toggleOne}
        onToggleAll={toggleAll}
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
