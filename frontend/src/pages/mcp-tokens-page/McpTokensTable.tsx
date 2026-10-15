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
import { useTranslation } from 'react-i18next';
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
  const { t } = useTranslation();
  const { mapName } = useMaps();

  if (!loading && tokens.length === 0) {
    return (
      <Typography variant="body2" color="text.secondary">
        {t('mcpTokens.empty')}
      </Typography>
    );
  }

  return (
    <TableContainer>
      <Table stickyHeader size="small">
        <TableHead>
          <TableRow>
            <TableCell>{t('common.name')}</TableCell>
            <TableCell>{t('mcpTokens.hint')}</TableCell>
            <TableCell>{t('mcpTokens.grantsLabel')}</TableCell>
            <TableCell>{t('mapsList.columns.created')}</TableCell>
            <TableCell>{t('mcpTokens.expires')}</TableCell>
            <TableCell>{t('apiKeysTable.lastUsed')}</TableCell>
            <TableCell>{t('common.actions')}</TableCell>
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
              <TableCell>
                {tok.expiresAt ? fmtDate(tok.expiresAt) : t('mcpTokens.lifetimeNever')}
              </TableCell>
              <TableCell>
                {tok.lastUsedAt ? fmtDate(tok.lastUsedAt) : t('apiKeysTable.never')}
              </TableCell>
              <TableCell>
                <Button
                  size="small"
                  color="error"
                  onClick={() => onRevoke(tok)}
                  aria-label={t('mcpTokens.revokeAria', { name: tok.name })}
                >
                  {t('mcpTokens.revoke')}
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableContainer>
  );
}
