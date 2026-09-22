import {
  Button,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Tooltip,
  Typography,
} from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { MapVersion } from '../../../api/types';
import { fmtDate } from '../../../lib/format';
import './VersionsTable.scss';

export default function VersionsTable({
  versions,
  currentVersion,
  isAdmin,
  canDelete = true,
  onDownload,
  onDelete,
}: {
  versions: MapVersion[];
  currentVersion: string;
  isAdmin: boolean;
  /** False for a map whose versions can't be deleted (a synced map). */
  canDelete?: boolean;
  onDownload: (version: string) => void;
  onDelete: (version: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>{t('versionsTable.columns.version')}</TableCell>
              <TableCell>{t('versionsTable.columns.created')}</TableCell>
              {isAdmin && <TableCell>{t('versionsTable.columns.actions')}</TableCell>}
            </TableRow>
          </TableHead>
          <TableBody>
            {versions.map((v) => (
              <TableRow key={v.version}>
                <TableCell>v{v.version}</TableCell>
                <TableCell>
                  {fmtDate(v.createdAt)}
                  <br />
                  <Typography variant="caption" color="text.secondary">
                    {t('mapRow.by', { name: v.createdBy })}
                  </Typography>
                </TableCell>
                {isAdmin && (
                  <TableCell>
                    <Button size="small" onClick={() => onDownload(v.version)}>
                      {t('common.download')}
                    </Button>
                    <Tooltip
                      title={
                        !canDelete
                          ? t('versionsTable.deleteSyncedTooltip')
                          : v.version === currentVersion
                            ? t('versionsTable.deleteCurrentTooltip')
                            : ''
                      }
                    >
                      <span>
                        <Button
                          size="small"
                          color="error"
                          disabled={!canDelete || v.version === currentVersion}
                          onClick={() => onDelete(v.version)}
                        >
                          {t('common.delete')}
                        </Button>
                      </span>
                    </Tooltip>
                  </TableCell>
                )}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {versions.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="versions-table__empty">
          {t('versionsTable.empty')}
        </Typography>
      )}
    </>
  );
}
