import {
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TableSortLabel,
} from '@mui/material';
import type { User } from '../../api/types';
import type { SortDirection } from '../../lib/sort';
import UserRow from './UserRow';
import type { UserSortKey } from './userSort';
import './UsersListCard.scss';

export default function UsersListCard({
  users,
  currentUsername,
  sortKey,
  sortDirection,
  onSort,
  onEdit,
  onOpenApiKeys,
  onDelete,
}: {
  users: User[];
  currentUsername: string | null;
  sortKey: UserSortKey;
  sortDirection: SortDirection;
  onSort: (key: UserSortKey) => void;
  onEdit: (u: User) => void;
  onOpenApiKeys: (u: User) => void;
  onDelete: (u: User) => void;
}) {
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
    <Paper className="users-list-card">
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              {sortCell('username', 'Username')}
              <TableCell>Permissions</TableCell>
              {sortCell('createdAt', 'Created')}
              <TableCell>Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {users.map((u) => (
              <UserRow
                key={u.username}
                u={u}
                self={u.username === currentUsername}
                onEdit={() => onEdit(u)}
                onOpenApiKeys={() => onOpenApiKeys(u)}
                onDelete={() => onDelete(u)}
              />
            ))}
            {users.length === 0 && (
              <TableRow>
                <TableCell colSpan={4} align="center">
                  No users found
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </TableContainer>
    </Paper>
  );
}
