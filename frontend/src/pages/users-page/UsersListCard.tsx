import {
  Checkbox,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TableSortLabel,
} from '@mui/material';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import type { User } from '../../api/types';
import { useLocalUsernames } from '../../hooks/useLocalUsernames';
import type { SortDirection } from '../../lib/sort';
import UserRow from './UserRow';
import type { UserSortKey } from './userSort';
import './UsersListCard.scss';

export default function UsersListCard({
  users,
  currentUsername,
  selected,
  onToggleOne,
  onToggleAll,
  sortKey,
  sortDirection,
  onSort,
  onEdit,
  onOpenApiKeys,
  onOpenApiTokens,
  onDelete,
}: {
  users: User[];
  currentUsername: string | null;
  selected: Set<string>;
  onToggleOne: (username: string, checked: boolean) => void;
  onToggleAll: (checked: boolean) => void;
  sortKey: UserSortKey;
  sortDirection: SortDirection;
  onSort: (key: UserSortKey) => void;
  onEdit: (u: User) => void;
  onOpenApiKeys: (u: User) => void;
  onOpenApiTokens: (u: User) => void;
  onDelete: (u: User) => void;
}) {
  const { t } = useTranslation();
  const localUsernames = useLocalUsernames();
  const localSet = useMemo(() => new Set(localUsernames), [localUsernames]);
  // Users other than yourself, since your own account can't be selected for bulk delete.
  const selectableUsers = users.filter((u) => u.username !== currentUsername);
  const allSelected =
    selectableUsers.length > 0 && selectableUsers.every((u) => selected.has(u.username));
  const someSelected = selectableUsers.some((u) => selected.has(u.username));

  const sortCell = (key: UserSortKey, label: string) => (
    <TableCell sortDirection={sortKey === key ? sortDirection : false}>
      <TableSortLabel
        active={sortKey === key}
        direction={sortKey === key ? sortDirection : 'asc'}
        onClick={() => onSort(key)}
      >
        {label}
      </TableSortLabel>
    </TableCell>
  );

  return (
    <TableContainer>
      <Table size="small">
        <TableHead>
          <TableRow>
            <TableCell padding="checkbox">
              <Checkbox
                checked={allSelected}
                indeterminate={someSelected && !allSelected}
                disabled={selectableUsers.length === 0}
                onChange={(e) => onToggleAll(e.target.checked)}
                slotProps={{ input: { 'aria-label': t('usersListCard.selectAll') } }}
              />
            </TableCell>
            {sortCell('username', t('login.usernameLabel'))}
            <TableCell>{t('mapFormModal.tabs.permissions')}</TableCell>
            {sortCell('createdAt', t('mapsList.columns.created'))}
            <TableCell>{t('mapsList.actions')}</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {users.map((u) => (
            <UserRow
              key={u.username}
              u={u}
              self={u.username === currentUsername}
              local={localSet.has(u.username)}
              selected={selected.has(u.username)}
              onToggleSelect={(checked) => onToggleOne(u.username, checked)}
              onEdit={() => onEdit(u)}
              onOpenApiKeys={() => onOpenApiKeys(u)}
              onOpenApiTokens={() => onOpenApiTokens(u)}
              onDelete={() => onDelete(u)}
            />
          ))}
          {users.length === 0 && (
            <TableRow>
              <TableCell colSpan={5} align="center">
                {t('usersListCard.empty')}
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </TableContainer>
  );
}
