import {
  Button,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import type { ApiToken } from '../../api/types';
import { fmtDate } from '../../lib/format';
import './ApiTokensTable.scss';

export default function ApiTokensTable({
  tokens,
  loading,
  onRevoke,
}: {
  tokens: ApiToken[];
  loading: boolean;
  onRevoke: (token: ApiToken) => void;
}) {
  if (!loading && tokens.length === 0) {
    return (
      <Typography variant="body2" color="text.secondary">
        No API tokens yet.
      </Typography>
    );
  }

  return (
    <TableContainer>
      <Table stickyHeader size="small">
        <TableHead>
          <TableRow>
            <TableCell>Name</TableCell>
            <TableCell>Token</TableCell>
            <TableCell>Created</TableCell>
            <TableCell>Expires</TableCell>
            <TableCell>Last used</TableCell>
            <TableCell>Actions</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {tokens.map((tok) => (
            <TableRow key={tok.id} hover>
              <TableCell>{tok.name}</TableCell>
              <TableCell className="api-tokens-table__hint">{tok.hint}</TableCell>
              <TableCell>{fmtDate(tok.createdAt)}</TableCell>
              <TableCell>{tok.expiresAt ? fmtDate(tok.expiresAt) : 'Never'}</TableCell>
              <TableCell>{tok.lastUsedAt ? fmtDate(tok.lastUsedAt) : 'never'}</TableCell>
              <TableCell>
                <Button
                  size="small"
                  color="error"
                  onClick={() => onRevoke(tok)}
                  aria-label={`Revoke API token ${tok.name}`}
                >
                  Revoke
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableContainer>
  );
}
