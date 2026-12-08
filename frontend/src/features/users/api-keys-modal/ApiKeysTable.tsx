import {
  Button,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import type { ApiKey } from '../../../api/types';
import { fmtDate } from '../../../lib/format';
import './ApiKeysTable.scss';

export default function ApiKeysTable({
  keys,
  onOpenScopes,
  onRevoke,
}: {
  keys: ApiKey[];
  onOpenScopes: (key: ApiKey) => void;
  onRevoke: (id: string) => void;
}) {
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Name</TableCell>
              <TableCell>Created</TableCell>
              <TableCell>Last used</TableCell>
              <TableCell>Scoped</TableCell>
              <TableCell>Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {keys.map((k) => (
              <TableRow key={k.id}>
                <TableCell>{k.name || '-'}</TableCell>
                <TableCell>
                  {fmtDate(k.createdAt)}
                  <br />
                  <Typography variant="caption" color="text.secondary">
                    {`by ${k.createdBy}`}
                  </Typography>
                </TableCell>
                <TableCell>{k.lastUsedAt ? fmtDate(k.lastUsedAt) : 'never'}</TableCell>
                <TableCell>
                  {k.scoped ? (
                    'Yes'
                  ) : (
                    <Typography variant="body2" color="text.secondary" component="span">
                      No
                    </Typography>
                  )}
                </TableCell>
                <TableCell>
                  <Stack direction="row" spacing={1}>
                    <Button size="small" onClick={() => onOpenScopes(k)}>
                      Scopes
                    </Button>
                    <Button size="small" color="error" onClick={() => onRevoke(k.id)}>
                      Revoke
                    </Button>
                  </Stack>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {keys.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="api-keys-table__empty">
          No API keys yet.
        </Typography>
      )}
    </>
  );
}
