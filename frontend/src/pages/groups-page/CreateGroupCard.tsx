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
import { useGroups } from '../../hooks/useGroups';
import { defaultPerms, type GroupPermState } from './groupPerms';
import './CreateGroupCard.scss';

export default function CreateGroupCard({
  onError,
}: {
  /** Receives the failure message (or null when a new attempt starts). */
  onError: (message: string | null) => void;
}) {
  const api = useApi();
  const { reloadGroups } = useGroups();
  const [name, setName] = useState('');
  const [ldapGroupDn, setLdapGroupDn] = useState('');
  const [oidcGroupClaim, setOidcGroupClaim] = useState('');
  const [perms, setPerms] = useState<GroupPermState>(defaultPerms);

  const createGroup = async (e: FormEvent) => {
    e.preventDefault();
    onError(null);
    try {
      await api.createGroup({ name, ldapGroupDn, oidcGroupClaim, ...perms });
      setName('');
      setLdapGroupDn('');
      setOidcGroupClaim('');
      setPerms(defaultPerms);
      await reloadGroups();
    } catch (err) {
      onError(err instanceof Error ? err.message : String(err));
    }
  };

  const cb = (key: keyof GroupPermState, label: string): ReactNode => (
    <FormControlLabel
      key={key}
      control={
        <Checkbox
          checked={perms[key]}
          onChange={(e) => setPerms((p) => ({ ...p, [key]: e.target.checked }))}
        />
      }
      label={label}
    />
  );

  return (
    <Paper className="create-group-card">
      <Typography variant="h6" component="h2" gutterBottom>
        Create group
      </Typography>
      <Typography variant="body2" color="text.secondary" className="create-group-card__note">
        Membership is never assigned here — it's fully derived from each member's LDAP{' '}
        <code>memberOf</code> or OIDC <code>groups</code> claim on every login. Set "LDAP group DN"
        and/or "OIDC groups claim value" below to link this group to a directory/identity-provider
        group; leave either blank if this group isn't sourced from that provider.
      </Typography>
      <Stack
        component="form"
        direction="row"
        spacing={2}
        useFlexGap
        className="create-group-card__form"
        onSubmit={createGroup}
      >
        <TextField
          label="Name"
          size="small"
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <TextField
          label="LDAP group DN (optional)"
          size="small"
          placeholder="cn=editors,ou=groups,dc=example,dc=com"
          className="create-group-card__ldap-dn-field"
          value={ldapGroupDn}
          onChange={(e) => setLdapGroupDn(e.target.value)}
        />
        <TextField
          label="OIDC groups claim value (optional)"
          size="small"
          placeholder="e.g. editors"
          value={oidcGroupClaim}
          onChange={(e) => setOidcGroupClaim(e.target.value)}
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
