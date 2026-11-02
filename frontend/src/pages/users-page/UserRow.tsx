import { Button, Checkbox, Chip, Stack, TableCell, TableRow } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { User } from '../../api/types';
import PermissionChips from '../../components/PermissionChips';
import { fmtDate } from '../../lib/format';
import './UserRow.scss';

export default function UserRow({
  u,
  self,
  local,
  selected,
  onToggleSelect,
  onEdit,
  onOpenApiKeys,
  onOpenApiTokens,
  onDelete,
}: {
  u: User;
  self: boolean;
  /** Left over from password login, so it can no longer sign in. */
  local: boolean;
  selected: boolean;
  onToggleSelect: (checked: boolean) => void;
  onEdit: () => void;
  onOpenApiKeys: () => void;
  onOpenApiTokens: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  return (
    <TableRow hover selected={selected}>
      <TableCell padding="checkbox">
        <Checkbox
          checked={selected}
          disabled={self}
          title={self ? t('userRow.cantDeleteSelf') : undefined}
          onChange={(e) => onToggleSelect(e.target.checked)}
          slotProps={{ input: { 'aria-label': t('groupRow.selectAria', { name: u.username }) } }}
        />
      </TableCell>
      <TableCell>
        {u.username}
        {self ? ` (${t('userRow.you')})` : ''}
        {local && (
          <Chip
            size="small"
            color="warning"
            variant="outlined"
            label={t('userRow.local')}
            title={t('userRow.localHint')}
            className="user-row__local-chip"
          />
        )}
      </TableCell>
      <TableCell>
        <PermissionChips perms={u} />
      </TableCell>
      <TableCell>{fmtDate(u.createdAt)}</TableCell>
      <TableCell className="user-row__actions">
        <Stack direction="row" spacing={1} useFlexGap className="user-row__action-buttons">
          <Button
            size="small"
            onClick={onEdit}
            aria-label={t('permissionsPanel.editAria', { name: u.username })}
          >
            {t('common.edit')}
          </Button>
          <Button
            size="small"
            onClick={onOpenApiKeys}
            aria-label={t('userRow.apiKeysOfAria', { name: u.username })}
          >
            {t('userRow.apiKeys')}
          </Button>
          <Button
            size="small"
            onClick={onOpenApiTokens}
            aria-label={t('userRow.apiTokensOfAria', { name: u.username })}
          >
            {t('userRow.apiTokens')}
          </Button>
          <Button
            size="small"
            color="error"
            disabled={self}
            title={self ? t('userRow.cantDeleteSelf') : undefined}
            aria-label={t('geoObjectGroupsDialog.deleteAria', { name: u.username })}
            onClick={onDelete}
          >
            {t('common.delete')}
          </Button>
        </Stack>
      </TableCell>
    </TableRow>
  );
}
