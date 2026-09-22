import { Checkbox, FormControl, FormControlLabel, FormGroup, FormLabel } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { AccountPermissions } from '../api/types';
import { permGroups, permLabels } from '../lib/permissions';
import './PermissionFields.scss';

/** The permission flags as grouped checkboxes, for the user and group dialogs. */
export default function PermissionFields({
  value,
  onChange,
}: {
  value: AccountPermissions;
  onChange: (next: AccountPermissions) => void;
}) {
  const { t } = useTranslation();
  const labels = permLabels(t);
  return (
    <div className="permission-fields">
      {permGroups(t).map(({ title, keys }) => (
        <FormControl key={title} component="fieldset" variant="standard">
          <FormLabel component="legend">{title}</FormLabel>
          <FormGroup>
            {keys.map((key) => (
              <FormControlLabel
                key={key}
                label={labels[key]}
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
