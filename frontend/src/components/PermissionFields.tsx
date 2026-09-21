import { Checkbox, FormControl, FormControlLabel, FormGroup, FormLabel } from '@mui/material';
import type { AccountPermissions } from '../api/types';
import { PERM_GROUPS, PERM_LABELS } from '../lib/permissions';
import './PermissionFields.scss';

/** The permission flags as grouped checkboxes, for the user and group dialogs. */
export default function PermissionFields({
  value,
  onChange,
}: {
  value: AccountPermissions;
  onChange: (next: AccountPermissions) => void;
}) {
  return (
    <div className="permission-fields">
      {PERM_GROUPS.map(({ title, keys }) => (
        <FormControl key={title} component="fieldset" variant="standard">
          <FormLabel component="legend">{title}</FormLabel>
          <FormGroup>
            {keys.map((key) => (
              <FormControlLabel
                key={key}
                label={PERM_LABELS[key]}
                control={
                  <Checkbox
                    size="small"
                    checked={value[key]}
                    onChange={(e) => onChange({ ...value, [key]: e.target.checked })}
                  />
                }
              />
            ))}
          </FormGroup>
        </FormControl>
      ))}
    </div>
  );
}
