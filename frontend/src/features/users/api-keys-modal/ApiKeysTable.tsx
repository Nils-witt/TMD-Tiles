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
import { useTranslation } from 'react-i18next';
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
  const { t } = useTranslation();
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>{t('common.name')}</TableCell>
              <TableCell>{t('mapsList.columns.created')}</TableCell>
              <TableCell>{t('apiKeysTable.lastUsed')}</TableCell>
              <TableCell>{t('apiKeysTable.scoped')}</TableCell>
              <TableCell>{t('mapsList.actions')}</TableCell>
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
                    {t('mapRow.by', { name: k.createdBy })}
                  </Typography>
                </TableCell>
                <TableCell>
                  {k.lastUsedAt ? fmtDate(k.lastUsedAt) : t('apiKeysTable.never')}
                </TableCell>
                <TableCell>
                  {k.scoped ? (
                    t('apiKeysTable.yes')
                  ) : (
                    <Typography variant="body2" color="text.secondary" component="span">
                      {t('apiKeysTable.no')}
                    </Typography>
                  )}
                </TableCell>
                <TableCell>
                  <Stack direction="row" spacing={1}>
                    <Button size="small" onClick={() => onOpenScopes(k)}>
                      {t('apiKeysTable.scopes')}
                    </Button>
                    <Button size="small" color="error" onClick={() => onRevoke(k.id)}>
                      {t('permissionsPanel.revoke')}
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
          {t('apiKeysTable.empty')}
        </Typography>
      )}
    </>
  );
}
