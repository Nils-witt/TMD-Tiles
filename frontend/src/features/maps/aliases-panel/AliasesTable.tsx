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
import type { MapAlias } from '../../../api/types';
import { fmtDate } from '../../../lib/format';
import './AliasesTable.scss';

export default function AliasesTable({
  aliases,
  onRemove,
}: {
  aliases: MapAlias[];
  onRemove: (alias: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>{t('aliases.table.alias')}</TableCell>
              <TableCell>{t('aliases.table.version')}</TableCell>
              <TableCell>{t('aliases.table.updated')}</TableCell>
              <TableCell>{t('aliases.table.actions')}</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {aliases.map((a) => (
              <TableRow key={a.alias}>
                <TableCell>{a.alias}</TableCell>
                <TableCell>{a.version}</TableCell>
                <TableCell>
                  {fmtDate(a.updatedAt)}
                  <br />
                  <Typography variant="caption" color="text.secondary">
                    {t('aliases.by', { name: a.updatedBy })}
                  </Typography>
                </TableCell>
                <TableCell>
                  <Button size="small" color="error" onClick={() => onRemove(a.alias)}>
                    {t('common.delete')}
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {aliases.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="aliases-table__empty">
          {t('aliases.empty')}
        </Typography>
      )}
    </>
  );
}
