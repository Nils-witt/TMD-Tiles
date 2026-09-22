import {
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { AuditLogEntry } from '../../api/types';
import { fmtDate } from '../../lib/format';
import './AuditEntriesTable.scss';

export default function AuditEntriesTable({ entries }: { entries: AuditLogEntry[] }) {
  const { t } = useTranslation();
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>{t('auditEntriesTable.time')}</TableCell>
              <TableCell>{t('auditEntriesTable.actor')}</TableCell>
              <TableCell>{t('auditEntriesTable.action')}</TableCell>
              <TableCell>{t('auditEntriesTable.entityType')}</TableCell>
              <TableCell>{t('auditEntriesTable.entityId')}</TableCell>
              <TableCell>{t('auditEntriesTable.detail')}</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {entries.map((e, i) => (
              <TableRow key={i}>
                <TableCell>{fmtDate(e.occurredAt)}</TableCell>
                <TableCell>{e.actor}</TableCell>
                <TableCell>{e.action}</TableCell>
                <TableCell>{e.entityType}</TableCell>
                <TableCell className="audit-entries-table__details">{e.entityId}</TableCell>
                <TableCell>{e.detail}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {entries.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="audit-entries-table__empty">
          {t('auditEntriesTable.empty')}
        </Typography>
      )}
    </>
  );
}
