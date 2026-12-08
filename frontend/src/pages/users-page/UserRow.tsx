import { Button, Checkbox, Stack, TableCell, TableRow } from '@mui/material';
import type { User } from '../../api/types';
import PermissionChips from '../../components/PermissionChips';
import { SERVICE_ACCOUNT_PREFIX } from '../../features/users/service-account-tokens-modal/ServiceAccountTokensModal';
import { fmtDate } from '../../lib/format';
import './UserRow.scss';

export default function UserRow({
  u,
  self,
  selected,
  onToggleSelect,
  onEdit,
  onOpenApiKeys,
  onOpenServiceAccountTokens,
  onDelete,
}: {
  u: User;
  self: boolean;
  selected: boolean;
  onToggleSelect: (checked: boolean) => void;
  onEdit: () => void;
  onOpenApiKeys: () => void;
  /** Only offered for service accounts: only their tokens are managed by
   * an admin. */
  onOpenServiceAccountTokens: () => void;
  onDelete: () => void;
}) {
  return (
    <TableRow hover selected={selected}>
      <TableCell padding="checkbox">
        <Checkbox
          checked={selected}
          disabled={self}
          title={self ? "You can't delete your own account" : undefined}
          onChange={(e) => onToggleSelect(e.target.checked)}
          slotProps={{ input: { 'aria-label': `Select ${u.username}` } }}
        />
      </TableCell>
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
          {u.username.startsWith(SERVICE_ACCOUNT_PREFIX) && (
            <Button
              size="small"
              onClick={onOpenServiceAccountTokens}
              aria-label={`API tokens of ${u.username}`}
            >
              API tokens
            </Button>
          )}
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
