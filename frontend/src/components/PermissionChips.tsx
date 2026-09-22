import { Chip, Stack, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { AccountPermissions } from '../api/types';
import { permGroups, permLabels } from '../lib/permissions';
import './PermissionChips.scss';

/** Read-only summary of the flags a user or group has been granted. */
export default function PermissionChips({ perms }: { perms: AccountPermissions }) {
  const { t } = useTranslation();
  const labels = permLabels(t);
  const permKeys = permGroups(t).flatMap((g) => g.keys);
  // An admin can do everything, so one chip says it better than eight.
  if (perms.isAdmin) return <Chip size="small" color="primary" label={labels.isAdmin} />;
  const granted = permKeys.filter((key) => perms[key]);
  if (granted.length === 0) {
    return (
      <Typography variant="body2" color="text.secondary">
        {t('common.noPermissions')}
      </Typography>
    );
  }
  return (
    <Stack direction="row" spacing={0.5} useFlexGap className="permission-chips">
      {granted.map((key) => (
        <Chip key={key} size="small" variant="outlined" label={labels[key]} />
      ))}
    </Stack>
  );
}
