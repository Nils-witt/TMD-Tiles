import { Button, Checkbox, Stack, TableCell, TableRow, Typography } from '@mui/material';
import type { Group } from '../../api/types';
import PermissionChips from '../../components/PermissionChips';
import { fmtDate } from '../../lib/format';
import './GroupRow.scss';

function LinkCell({ value }: { value?: string }) {
  return (
    <TableCell className="group-row__link">
      {value || (
        <Typography variant="body2" color="text.secondary" component="span">
          not linked
        </Typography>
      )}
    </TableCell>
  );
}

export default function GroupRow({
  g,
  selected,
  onToggleSelect,
  onEdit,
  onDelete,
}: {
  g: Group;
  selected: boolean;
  onToggleSelect: (checked: boolean) => void;
  onEdit: () => void;
  onDelete: () => void;
}) {
  return (
    <TableRow hover selected={selected}>
      <TableCell padding="checkbox">
        <Checkbox
          checked={selected}
          onChange={(e) => onToggleSelect(e.target.checked)}
          slotProps={{ input: { 'aria-label': `Select ${g.name}` } }}
        />
      </TableCell>
      <TableCell>{g.name}</TableCell>
      <TableCell>
        <PermissionChips perms={g} />
      </TableCell>
      <LinkCell value={g.ldapGroupDn} />
      <LinkCell value={g.oidcGroupClaim} />
      <TableCell>{fmtDate(g.createdAt)}</TableCell>
      <TableCell className="group-row__actions">
        <Stack direction="row" spacing={1}>
          <Button size="small" onClick={onEdit} aria-label={`Edit ${g.name}`}>
            Edit
          </Button>
          <Button size="small" color="error" onClick={onDelete} aria-label={`Delete ${g.name}`}>
            Delete
          </Button>
        </Stack>
      </TableCell>
    </TableRow>
  );
}
