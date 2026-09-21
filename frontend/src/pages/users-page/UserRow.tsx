import { Button, Stack, TableCell, TableRow } from '@mui/material';
import type { User } from '../../api/types';
import PermissionChips from '../../components/PermissionChips';
import { fmtDate } from '../../lib/format';
import './UserRow.scss';

export default function UserRow({
  u,
  self,
  onEdit,
  onOpenApiKeys,
  onDelete,
}: {
  u: User;
  self: boolean;
  onEdit: () => void;
  onOpenApiKeys: () => void;
  onDelete: () => void;
}) {
  return (
    <TableRow hover>
      <TableCell>
        {u.username}
        {self ? ' (you)' : ''}
      </TableCell>
      <TableCell>
        <PermissionChips perms={u} />
      </TableCell>
      <TableCell>{fmtDate(u.createdAt)}</TableCell>
      <TableCell className="user-row__actions">
        <Stack direction="row" spacing={1} useFlexGap className="user-row__action-buttons">
          <Button size="small" onClick={onEdit} aria-label={`Edit ${u.username}`}>
            Edit
          </Button>
          <Button size="small" onClick={onOpenApiKeys} aria-label={`API keys of ${u.username}`}>
            API keys
          </Button>
          <Button
            size="small"
            color="error"
            disabled={self}
            title={self ? "You can't delete your own account" : undefined}
            aria-label={`Delete ${u.username}`}
            onClick={onDelete}
          >
            Delete
          </Button>
        </Stack>
      </TableCell>
    </TableRow>
  );
}
