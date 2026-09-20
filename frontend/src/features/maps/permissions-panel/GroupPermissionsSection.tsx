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
import { useGroups } from '../../../hooks/useGroups';
import { useMapGroupPermissions } from '../../../hooks/useMapGroupPermissions';
import GrantCheckboxFields from './GrantCheckboxFields';
import GroupPermRow from './GroupPermRow';
import { defaultGrant, type GrantFormState } from './grantForm';
import './GroupPermissionsSection.scss';

export default function GroupPermissionsSection({ map }: { map: MapSummary }) {
  const api = useApi();
  const { groups, groupName } = useGroups();
  const {
    groupGrants,
    error: loadGroupError,
    reloadGroupPermissions,
  } = useMapGroupPermissions(map.uuid);
  const [groupError, setGroupError] = useState<string | null>(null);
  const [addGroup, setAddGroup] = useState('');
  const [addGroupGrant, setAddGroupGrant] = useState<GrantFormState>(defaultGrant);

  const grantGroup = async (groupId: string, grant: GrantFormState) => {
    setGroupError(null);
    try {
      await api.setMapGroupPermission(map.uuid, groupId, grant);
      await reloadGroupPermissions();
    } catch (err) {
      setGroupError(err instanceof Error ? err.message : String(err));
    }
  };

  const revokeGroup = async (groupId: string) => {
    setGroupError(null);
    try {
      await api.deleteMapGroupPermission(map.uuid, groupId);
      await reloadGroupPermissions();
    } catch (err) {
      setGroupError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <Typography variant="h6" component="h2" className="group-permissions-section__title">
        Group permissions
      </Typography>
      <ErrorBanner message={groupError ?? loadGroupError} />
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Group</TableCell>
              <TableCell align="center">View</TableCell>
              <TableCell align="center">Edit</TableCell>
              <TableCell align="center">Delete</TableCell>
              <TableCell align="center">Geo edit</TableCell>
              <TableCell align="center">Geo delete</TableCell>
              <TableCell>Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {groupGrants.map((g) => (
              <GroupPermRow
                key={g.groupId}
                grant={g}
                name={groupName(g.groupId)}
                onSave={(v) => grantGroup(g.groupId, v)}
                onRevoke={() => revokeGroup(g.groupId)}
              />
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {groupGrants.length === 0 && (
        <Typography
          variant="body2"
          color="text.secondary"
          className="group-permissions-section__empty"
        >
          No per-group grants yet.
        </Typography>
      )}
      <Stack direction="row" spacing={2} useFlexGap className="group-permissions-section__add-form">
        <FormControl size="small" className="group-permissions-section__select">
          <InputLabel id="group-perm-add-group-label">Add group</InputLabel>
          <Select
            labelId="group-perm-add-group-label"
            label="Add group"
            value={addGroup}
            onChange={(e) => setAddGroup(e.target.value)}
          >
            <MenuItem value="">
              <em>None</em>
            </MenuItem>
            {groups.map((g) => (
              <MenuItem key={g.id} value={g.id}>
                {g.name}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <GrantCheckboxFields
          value={addGroupGrant}
          onChange={(patch) => setAddGroupGrant((v) => ({ ...v, ...patch }))}
        />
        <Button
          variant="contained"
          disabled={!addGroup}
          onClick={() => grantGroup(addGroup, addGroupGrant)}
        >
          Grant
        </Button>
      </Stack>
    </>
  );
}
