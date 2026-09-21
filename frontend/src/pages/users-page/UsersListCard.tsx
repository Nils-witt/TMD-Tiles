import { useState } from 'react';
import {
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
} from '@mui/material';
import { useAuth } from '../../hooks/useAuth';
import ErrorBanner from '../../components/ErrorBanner';
import { useUsers } from '../../hooks/useUsers';
import ApiKeysModal from '../../features/users/api-keys-modal/ApiKeysModal';
import UserRow from './UserRow';
import './UsersListCard.scss';

export default function UsersListCard({ error }: { error: string | null }) {
  const { users, reloadUsers } = useUsers();
  const { username: currentUsername } = useAuth();
  const [apiKeysUser, setApiKeysUser] = useState<string | null>(null);

  return (
    <>
      <Paper className="users-list-card">
        <ErrorBanner message={error} />
        <TableContainer>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Username</TableCell>
                <TableCell align="center">Create</TableCell>
                <TableCell align="center">Edit</TableCell>
                <TableCell align="center">Delete</TableCell>
                <TableCell align="center">Geo edit</TableCell>
                <TableCell align="center">Geo delete</TableCell>
                <TableCell align="center">View all</TableCell>
                <TableCell align="center">All versions</TableCell>
                <TableCell align="center">Admin</TableCell>
                <TableCell>New password</TableCell>
                <TableCell>Created</TableCell>
                <TableCell>Actions</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {users.map((u) => (
                <UserRow
                  key={u.username}
                  u={u}
                  self={u.username === currentUsername}
                  onReload={reloadUsers}
                  onOpenApiKeys={() => setApiKeysUser(u.username)}
                />
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      </Paper>

      <ApiKeysModal username={apiKeysUser} onClose={() => setApiKeysUser(null)} />
    </>
  );
}
