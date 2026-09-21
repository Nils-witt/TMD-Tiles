import {
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import ErrorBanner from '../../components/ErrorBanner';
import { useGroups } from '../../hooks/useGroups';
import GroupRow from './GroupRow';
import './GroupsListCard.scss';

export default function GroupsListCard({ error }: { error: string | null }) {
  const { groups, reloadGroups } = useGroups();

  return (
    <Paper className="groups-list-card">
      <ErrorBanner message={error} />
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Name</TableCell>
              <TableCell align="center">Create</TableCell>
              <TableCell align="center">Edit</TableCell>
              <TableCell align="center">Delete</TableCell>
              <TableCell align="center">Geo edit</TableCell>
              <TableCell align="center">Geo delete</TableCell>
              <TableCell align="center">View all</TableCell>
              <TableCell align="center">All versions</TableCell>
              <TableCell align="center">Admin</TableCell>
              <TableCell>LDAP group DN</TableCell>
              <TableCell>OIDC groups claim value</TableCell>
              <TableCell>Created</TableCell>
              <TableCell>Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {groups.map((g) => (
              <GroupRow key={g.id} g={g} onReload={reloadGroups} />
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {groups.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="groups-list-card__empty">
          No groups yet.
        </Typography>
      )}
      <Typography variant="body2" color="text.secondary" className="groups-list-card__note">
        Every member of a group inherits its permission flags (OR'd with their own) and any per-map
        grants made to the group under a map's "Permissions" — see "Group permissions" there.
      </Typography>
    </Paper>
  );
}
