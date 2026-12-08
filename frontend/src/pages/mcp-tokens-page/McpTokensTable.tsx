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
import type { McpToken } from '../../api/types';
import { useMaps } from '../../hooks/useMaps';
import { fmtDate } from '../../lib/format';
import McpTokenGrantChips from './McpTokenGrantChips';
import './McpTokensTable.scss';

export default function McpTokensTable({
  tokens,
  loading,
  onRevoke,
}: {
  tokens: McpToken[];
  loading: boolean;
  onRevoke: (token: McpToken) => void;
}) {
  const { mapName } = useMaps();

  if (!loading && tokens.length === 0) {
    return (
      <Typography variant="body2" color="text.secondary">
        No MCP tokens yet.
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
            <TableCell>Access</TableCell>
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
              <TableCell className="mcp-tokens-table__hint">{tok.hint}</TableCell>
              <TableCell>
                <McpTokenGrantChips grants={tok.grants} mapName={mapName} />
              </TableCell>
              <TableCell>{fmtDate(tok.createdAt)}</TableCell>
              <TableCell>{tok.expiresAt ? fmtDate(tok.expiresAt) : 'Never'}</TableCell>
              <TableCell>{tok.lastUsedAt ? fmtDate(tok.lastUsedAt) : 'never'}</TableCell>
              <TableCell>
                <Button
                  size="small"
                  color="error"
                  onClick={() => onRevoke(tok)}
                  aria-label={`Revoke token ${tok.name}`}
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
