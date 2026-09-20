import { useState } from 'react';
import {
  Button,
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import { useApi } from '../../../hooks/useApi';
import type { MapSummary } from '../../../api/types';
import ErrorBanner from '../../../components/ErrorBanner';
import { useUsers } from '../../../hooks/useUsers';
import { useMapPermissions } from '../../../hooks/useMapPermissions';
import GrantCheckboxFields from './GrantCheckboxFields';
import UserPermRow from './UserPermRow';
import { defaultGrant, type GrantFormState } from './grantForm';
import './UserPermissionsSection.scss';

export default function UserPermissionsSection({ map }: { map: MapSummary }) {
  const api = useApi();
  const { users } = useUsers();
  const { grants, error: loadError, reloadPermissions } = useMapPermissions(map.uuid);
  const [error, setError] = useState<string | null>(null);
  const [addUser, setAddUser] = useState('');
  const [addGrant, setAddGrant] = useState<GrantFormState>(defaultGrant);

  const grantUser = async (username: string, grant: GrantFormState) => {
    setError(null);
    try {
      await api.setMapPermission(map.uuid, username, grant);
      await reloadPermissions();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const revokeUser = async (username: string) => {
    setError(null);
    try {
      await api.deleteMapPermission(map.uuid, username);
      await reloadPermissions();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <ErrorBanner message={error ?? loadError} />
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>User</TableCell>
              <TableCell align="center">View</TableCell>
              <TableCell align="center">Edit</TableCell>
              <TableCell align="center">Delete</TableCell>
              <TableCell align="center">Geo edit</TableCell>
              <TableCell align="center">Geo delete</TableCell>
              <TableCell>Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {grants.map((g) => (
              <UserPermRow
                key={g.username}
                grant={g}
                onSave={(v) => grantUser(g.username, v)}
                onRevoke={() => revokeUser(g.username)}
              />
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {grants.length === 0 && (
        <Typography
          variant="body2"
          color="text.secondary"
          className="user-permissions-section__empty"
        >
          No per-map grants yet.
        </Typography>
      )}
      <Stack direction="row" spacing={2} useFlexGap className="user-permissions-section__add-form">
        <FormControl size="small" className="user-permissions-section__select">
          <InputLabel id="perm-add-user-label">Add user</InputLabel>
          <Select
            labelId="perm-add-user-label"
            label="Add user"
            value={addUser}
            onChange={(e) => setAddUser(e.target.value)}
          >
            <MenuItem value="">
              <em>None</em>
            </MenuItem>
            {users.map((u) => (
              <MenuItem key={u.username} value={u.username}>
                {u.username}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <GrantCheckboxFields
          value={addGrant}
          onChange={(patch) => setAddGrant((v) => ({ ...v, ...patch }))}
        />
        <Button
          variant="contained"
          disabled={!addUser}
          onClick={() => grantUser(addUser, addGrant)}
        >
          Grant
        </Button>
      </Stack>
    </>
  );
}
