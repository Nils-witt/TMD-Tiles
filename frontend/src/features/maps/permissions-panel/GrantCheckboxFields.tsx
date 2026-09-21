import { Checkbox, FormControlLabel } from '@mui/material';
import { GRANT_FIELDS, type GrantFormState } from './grantForm';
import './GrantCheckboxFields.scss';

/** The checkboxes of a per-map grant, wrapping to the width they're given. */
export default function GrantCheckboxFields({
  value,
  onChange,
}: {
  value: GrantFormState;
  onChange: (patch: Partial<GrantFormState>) => void;
}) {
  return (
    <div className="grant-fields">
      {GRANT_FIELDS.map(({ key, label }) => (
        <FormControlLabel
          key={key}
          control={
            <Checkbox
              checked={value[key]}
              onChange={(e) => onChange({ [key]: e.target.checked })}
            />
          }
          label={label}
        />
      ))}
    </div>
  );
}
