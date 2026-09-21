import { Chip, Stack, Typography } from '@mui/material';
import type { AccountPermissions } from '../api/types';
import { PERM_GROUPS, PERM_LABELS } from '../lib/permissions';
import './PermissionChips.scss';

const PERM_KEYS = PERM_GROUPS.flatMap((g) => g.keys);

/** Read-only summary of the flags a user or group has been granted. */
export default function PermissionChips({ perms }: { perms: AccountPermissions }) {
  // An admin can do everything, so one chip says it better than eight.
  if (perms.isAdmin) return <Chip size="small" color="primary" label={PERM_LABELS.isAdmin} />;
  const granted = PERM_KEYS.filter((key) => perms[key]);
  if (granted.length === 0) {
    return (
      <Typography variant="body2" color="text.secondary">
        No permissions
      </Typography>
    );
  }
  return (
    <Stack direction="row" spacing={0.5} useFlexGap className="permission-chips">
      {granted.map((key) => (
        <Chip key={key} size="small" variant="outlined" label={PERM_LABELS[key]} />
      ))}
    </Stack>
  );
}
