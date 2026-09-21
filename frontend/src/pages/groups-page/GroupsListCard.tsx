import {
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TableSortLabel,
  Typography,
} from '@mui/material';
import type { Group } from '../../api/types';
import type { SortDirection } from '../../lib/sort';
import GroupRow from './GroupRow';
import type { GroupSortKey } from './groupSort';
import './GroupsListCard.scss';

export default function GroupsListCard({
  groups,
  totalCount,
  sortKey,
  sortDirection,
  onSort,
  onEdit,
  onDelete,
}: {
  groups: Group[];
  /** Groups before filtering, to tell "none yet" from "none match". */
  totalCount: number;
  sortKey: GroupSortKey;
  sortDirection: SortDirection;
  onSort: (key: GroupSortKey) => void;
  onEdit: (g: Group) => void;
  onDelete: (g: Group) => void;
}) {
  const sortCell = (key: GroupSortKey, label: string) => (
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
    <Paper className="groups-list-card">
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              {sortCell('name', 'Name')}
              <TableCell>Permissions</TableCell>
              <TableCell>LDAP group DN</TableCell>
              <TableCell>OIDC groups claim value</TableCell>
              {sortCell('createdAt', 'Created')}
              <TableCell>Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {groups.map((g) => (
              <GroupRow key={g.id} g={g} onEdit={() => onEdit(g)} onDelete={() => onDelete(g)} />
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {groups.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="groups-list-card__empty">
          {totalCount === 0 ? 'No groups yet.' : 'No groups match your search.'}
        </Typography>
      )}
      <Typography variant="body2" color="text.secondary" className="groups-list-card__note">
        Every member of a group inherits its permission flags (OR'd with their own) and any per-map
        grants made to the group under a map's "Permissions" — see "Group permissions" there.
      </Typography>
    </Paper>
  );
}
