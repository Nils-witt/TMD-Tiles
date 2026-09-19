import { Checkbox, TableCell } from '@mui/material';
import type { GrantFormState } from './grantForm';

export default function GrantCheckboxes({
  value,
  onChange,
}: {
  value: GrantFormState;
  onChange: (patch: Partial<GrantFormState>) => void;
}) {
  return (
    <>
      <TableCell align="center" padding="checkbox">
        <Checkbox
          checked={value.canView}
          onChange={(e) => onChange({ canView: e.target.checked })}
        />
      </TableCell>
      <TableCell align="center" padding="checkbox">
        <Checkbox
          checked={value.canEdit}
          onChange={(e) => onChange({ canEdit: e.target.checked })}
        />
      </TableCell>
      <TableCell align="center" padding="checkbox">
        <Checkbox
          checked={value.canDelete}
          onChange={(e) => onChange({ canDelete: e.target.checked })}
        />
      </TableCell>
      <TableCell align="center" padding="checkbox">
        <Checkbox
          checked={value.canEditGeoObjects}
          onChange={(e) => onChange({ canEditGeoObjects: e.target.checked })}
        />
      </TableCell>
      <TableCell align="center" padding="checkbox">
        <Checkbox
          checked={value.canDeleteGeoObjects}
          onChange={(e) => onChange({ canDeleteGeoObjects: e.target.checked })}
        />
      </TableCell>
    </>
  );
}
