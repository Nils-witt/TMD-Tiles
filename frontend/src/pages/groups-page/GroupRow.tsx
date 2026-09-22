import { Button, Checkbox, Stack, TableCell, TableRow, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { Group } from '../../api/types';
import PermissionChips from '../../components/PermissionChips';
import { fmtDate } from '../../lib/format';
import './GroupRow.scss';

function LinkCell({ value }: { value?: string }) {
  const { t } = useTranslation();
  return (
    <TableCell className="group-row__link">
      {value || (
        <Typography variant="body2" color="text.secondary" component="span">
          {t('groupRow.notLinked')}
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
  const { t } = useTranslation();
  return (
    <TableRow hover selected={selected}>
      <TableCell padding="checkbox">
        <Checkbox
          checked={selected}
          onChange={(e) => onToggleSelect(e.target.checked)}
          slotProps={{ input: { 'aria-label': t('groupRow.selectAria', { name: g.name }) } }}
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
          <Button
            size="small"
            onClick={onEdit}
            aria-label={t('permissionsPanel.editAria', { name: g.name })}
          >
            {t('common.edit')}
          </Button>
          <Button
            size="small"
            color="error"
            onClick={onDelete}
            aria-label={t('geoObjectGroupsDialog.deleteAria', { name: g.name })}
          >
            {t('common.delete')}
          </Button>
        </Stack>
      </TableCell>
    </TableRow>
  );
}
