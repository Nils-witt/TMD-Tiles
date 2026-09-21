import { Chip, IconButton, Tooltip, Typography } from '@mui/material';
import DeleteIcon from '@mui/icons-material/Delete';
import EditIcon from '@mui/icons-material/Edit';
import { GRANT_FIELDS, type GrantFormState } from './grantForm';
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
  const flags = GRANT_FIELDS.filter(({ key }) => grant[key]);
  return (
    <li className="grant-row">
      <div className="grant-row__main">
        <Typography variant="body2" className="grant-row__name">
          {name}
        </Typography>
        <div className="grant-row__flags">
          {flags.length === 0 ? (
            <Typography variant="caption" color="text.secondary">
              No access
            </Typography>
          ) : (
            flags.map(({ key, chip }) => <Chip key={key} label={chip} size="small" />)
          )}
        </div>
      </div>
      <div className="grant-row__actions">
        <Tooltip title="Edit">
          <IconButton size="small" aria-label={`Edit ${name}`} onClick={onEdit}>
            <EditIcon fontSize="small" />
          </IconButton>
        </Tooltip>
        <Tooltip title="Revoke">
          <IconButton size="small" color="error" aria-label={`Revoke ${name}`} onClick={onRevoke}>
            <DeleteIcon fontSize="small" />
          </IconButton>
        </Tooltip>
      </div>
    </li>
  );
}
