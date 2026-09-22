import { Chip, IconButton, Tooltip, Typography } from '@mui/material';
import DeleteIcon from '@mui/icons-material/Delete';
import EditIcon from '@mui/icons-material/Edit';
import { useTranslation } from 'react-i18next';
import { grantFields, type GrantFormState } from './grantForm';
import './GrantRow.scss';

/** One existing grant: who holds it, which flags it sets, and the actions on
 * it. Meant for a list (`<ul className="grant-list">`). */
export default function GrantRow({
  name,
  grant,
  onEdit,
  onRevoke,
}: {
  name: string;
  grant: GrantFormState;
  onEdit: () => void;
  onRevoke: () => void;
}) {
  const { t } = useTranslation();
  const flags = grantFields(t).filter(({ key }) => grant[key]);
  return (
    <li className="grant-row">
      <div className="grant-row__main">
        <Typography variant="body2" className="grant-row__name">
          {name}
        </Typography>
        <div className="grant-row__flags">
          {flags.length === 0 ? (
            <Typography variant="caption" color="text.secondary">
              {t('permissionsPanel.noAccess')}
            </Typography>
          ) : (
            flags.map(({ key, chip }) => <Chip key={key} label={chip} size="small" />)
          )}
        </div>
      </div>
      <div className="grant-row__actions">
        <Tooltip title={t('common.edit')}>
          <IconButton
            size="small"
            aria-label={t('permissionsPanel.editAria', { name })}
            onClick={onEdit}
          >
            <EditIcon fontSize="small" />
          </IconButton>
        </Tooltip>
        <Tooltip title={t('permissionsPanel.revokeTooltip')}>
          <IconButton
            size="small"
            color="error"
            aria-label={t('permissionsPanel.revokeAria', { name })}
            onClick={onRevoke}
          >
            <DeleteIcon fontSize="small" />
          </IconButton>
        </Tooltip>
      </div>
    </li>
  );
}
