import { Checkbox, FormControlLabel } from '@mui/material';
import { useTranslation } from 'react-i18next';
import { grantFields, type GrantFormState } from './grantForm';
import './GrantCheckboxFields.scss';

/** The checkboxes of a per-map grant, wrapping to the width they're given. */
export default function GrantCheckboxFields({
  value,
  onChange,
}: {
  value: GrantFormState;
  onChange: (patch: Partial<GrantFormState>) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="grant-fields">
      {grantFields(t).map(({ key, label }) => (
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
