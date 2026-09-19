import { useState } from 'react';
import { Button, Stack, TableCell, TableRow } from '@mui/material';
import type { MapPermission } from '../../../api/types';
import GrantCheckboxes from './GrantCheckboxes';
import type { GrantFormState } from './grantForm';

export default function UserPermRow({
  grant,
  onSave,
  onRevoke,
}: {
  grant: MapPermission;
  onSave: (v: GrantFormState) => void;
  onRevoke: () => void;
}) {
  const [value, setValue] = useState<GrantFormState>(grant);
  return (
    <TableRow>
      <TableCell>{grant.username}</TableCell>
      <GrantCheckboxes value={value} onChange={(patch) => setValue((v) => ({ ...v, ...patch }))} />
      <TableCell>
        <Stack direction="row" spacing={1}>
          <Button size="small" onClick={() => onSave(value)}>
            Save
          </Button>
          <Button size="small" color="error" onClick={onRevoke}>
            Revoke
          </Button>
        </Stack>
      </TableCell>
    </TableRow>
  );
}
