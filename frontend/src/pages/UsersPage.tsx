import { useMemo, useState } from 'react';
import { Box, Button, TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { AccountPermissions, User } from '../api/types';
import ErrorBanner from '../components/ErrorBanner';
import ApiKeysModal from '../features/users/api-keys-modal/ApiKeysModal';
import ServiceAccountTokensModal, {
  SERVICE_ACCOUNT_PREFIX,
} from '../features/users/service-account-tokens-modal/ServiceAccountTokensModal';
import { useApi } from '../hooks/useApi';
import { useCurrentPermissions } from '../hooks/useCurrentPermissions';
import { useConfirm } from '../hooks/useConfirm';
import { useUsers } from '../hooks/useUsers';
import type { SortDirection } from '../lib/sort';
import ServiceAccountDialog from './users-page/ServiceAccountDialog';
import UserDialog from './users-page/UserDialog';
import UsersListCard from './users-page/UsersListCard';
import { filterUsers, sortUsers, type UserSortKey } from './users-page/userSort';
import './users-page/UsersToolbar.scss';
import SymbolIcon from '@/components/symbols/SymbolIcon';

export default function UsersPage() {
  const { t } = useTranslation();
  const api = useApi();
  const confirm = useConfirm();
  const { users, reloadUsers } = useUsers();
  const { username: currentUsername } = useCurrentPermissions();

  const [search, setSearch] = useState('');
  const [sortKey, setSortKey] = useState<UserSortKey>('username');
  const [sortDirection, setSortDirection] = useState<SortDirection>('asc');
  // The edited user stays set while the dialog closes, so its title doesn't
  // go blank during the exit animation.
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingUser, setEditingUser] = useState<User | null>(null);
  const [apiKeysUser, setApiKeysUser] = useState<string | null>(null);
  // The service account whose tokens are shown, without "service:".
  const [serviceAccount, setServiceAccount] = useState<string | null>(null);
  const [serviceAccountDialogOpen, setServiceAccountDialogOpen] = useState(false);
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

  const openDialog = (user: User) => {
    setEditingUser(user);
    setDialogOpen(true);
  };

  const onSubmit = async (perms: AccountPermissions) => {
    if (!editingUser) return;
    await api.updateUser(editingUser.username, perms);
    await reloadUsers();
  };

  const onDelete = async (u: User) => {
    const ok = await confirm({
      title: t('users.deleteUserTitle'),
      message: t('users.deleteUserMessage', { username: u.username }),
      confirmLabel: t('common.delete'),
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
      title: t('users.deleteUsersTitle'),
      message: t('users.deleteUsersMessage', { count: usernames.length }),
      confirmLabel: t('common.delete'),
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
      setError(t('users.failedToDelete', { names: failed.join(', ') }));
    }
  };

  return (
    <Box>
      <div className="users-toolbar">
        <TextField
          label={t('users.searchLabel')}
          size="small"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <Box sx={{ display: 'flex', gap: 2 }}>
          <Button variant="outlined" onClick={() => setServiceAccountDialogOpen(true)}>
            {t('apiTokens.serviceAccountButton')}
          </Button>
          {selected.size > 0 && (
            <Button
              variant="outlined"
              color="error"
              startIcon={<SymbolIcon name="delete" />}
              onClick={() => void onBulkDelete()}
            >
              {t('users.deleteSelected', { count: selected.size })}
            </Button>
          )}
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
        onOpenServiceAccountTokens={(u) =>
          setServiceAccount(u.username.slice(SERVICE_ACCOUNT_PREFIX.length))
        }
        onDelete={(u) => void onDelete(u)}
      />
      <UserDialog
        open={dialogOpen}
        user={editingUser}
        onClose={() => setDialogOpen(false)}
        onSubmit={onSubmit}
      />
      <ApiKeysModal username={apiKeysUser} onClose={() => setApiKeysUser(null)} />
      <ServiceAccountDialog
        open={serviceAccountDialogOpen}
        onClose={() => setServiceAccountDialogOpen(false)}
        onOpen={setServiceAccount}
      />
      <ServiceAccountTokensModal
        name={serviceAccount}
        onClose={() => {
          setServiceAccount(null);
          // Opening a new service account's tokens created its account.
          void reloadUsers();
        }}
      />
    </Box>
  );
}
