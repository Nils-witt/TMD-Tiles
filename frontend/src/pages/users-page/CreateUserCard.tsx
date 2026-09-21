import { useState, type FormEvent, type ReactNode } from 'react';
import {
  Button,
  Checkbox,
  FormControlLabel,
  Paper,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import { useApi } from '../../hooks/useApi';
import { useUsers } from '../../hooks/useUsers';
import { defaultCreatePerms, type UserPermState } from './userPerms';
import './CreateUserCard.scss';

export default function CreateUserCard({
  onError,
}: {
  /** Receives the failure message (or null when a new attempt starts). */
  onError: (message: string | null) => void;
}) {
  const api = useApi();
  const { reloadUsers } = useUsers();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [createPerms, setCreatePerms] = useState<UserPermState>(defaultCreatePerms);

  const createUser = async (e: FormEvent) => {
    e.preventDefault();
    onError(null);
    try {
      await api.createUser({ username, password, ...createPerms });
      setUsername('');
      setPassword('');
      setCreatePerms(defaultCreatePerms);
      await reloadUsers();
    } catch (err) {
      onError(err instanceof Error ? err.message : String(err));
    }
  };

  const cb = (key: keyof UserPermState, label: string): ReactNode => (
    <FormControlLabel
      key={key}
      control={
        <Checkbox
          checked={createPerms[key]}
          onChange={(e) => setCreatePerms((p) => ({ ...p, [key]: e.target.checked }))}
        />
      }
      label={label}
    />
  );

  return (
    <Paper className="create-user-card">
      <Typography variant="h6" component="h2" gutterBottom>
        Create user
      </Typography>
      <Stack
        component="form"
        direction="row"
        spacing={2}
        useFlexGap
        className="create-user-card__form"
        onSubmit={createUser}
      >
        <TextField
          label="Username"
          size="small"
          required
          value={username}
          onChange={(e) => setUsername(e.target.value)}
        />
        <TextField
          label="Password"
          type="password"
          size="small"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {cb('canCreate', 'Can create')}
        {cb('canEdit', 'Can edit')}
        {cb('canDelete', 'Can delete')}
        {cb('canEditGeoObjects', 'Can edit geo objects')}
        {cb('canDeleteGeoObjects', 'Can delete geo objects')}
        {cb('canViewAll', 'Can view all maps')}
        {cb('canViewAllVersions', 'Can view all versions')}
        {cb('isAdmin', 'Admin')}
        <Button type="submit" variant="contained">
          Create
        </Button>
      </Stack>
    </Paper>
  );
}
