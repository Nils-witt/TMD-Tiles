import { Checkbox, FormControlLabel } from '@mui/material';
import type { GrantFormState } from './grantForm';

export default function GrantCheckboxFields({
  value,
  onChange,
}: {
  value: GrantFormState;
  onChange: (patch: Partial<GrantFormState>) => void;
}) {
  return (
    <>
      <FormControlLabel
        control={
          <Checkbox
            checked={value.canView}
            onChange={(e) => onChange({ canView: e.target.checked })}
          />
        }
        label="Can view"
      />
      <FormControlLabel
        control={
          <Checkbox
            checked={value.canEdit}
            onChange={(e) => onChange({ canEdit: e.target.checked })}
          />
        }
        label="Can edit"
      />
      <FormControlLabel
        control={
          <Checkbox
            checked={value.canDelete}
            onChange={(e) => onChange({ canDelete: e.target.checked })}
          />
        }
        label="Can delete"
      />
      <FormControlLabel
        control={
          <Checkbox
            checked={value.canEditGeoObjects}
            onChange={(e) => onChange({ canEditGeoObjects: e.target.checked })}
          />
        }
        label="Can edit geo objects"
      />
      <FormControlLabel
        control={
          <Checkbox
            checked={value.canDeleteGeoObjects}
            onChange={(e) => onChange({ canDeleteGeoObjects: e.target.checked })}
          />
        }
        label="Can delete geo objects"
      />
    </>
  );
}
