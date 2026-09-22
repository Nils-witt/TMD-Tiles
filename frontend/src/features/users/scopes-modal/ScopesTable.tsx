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
import type { ApiKeyScope } from '../../../api/types';
import './ScopesTable.scss';

export default function ScopesTable({
  scopes,
  mapName,
  onRemove,
}: {
  scopes: ApiKeyScope[];
  mapName: (mapUuid: string) => string;
  onRemove: (mapId: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>{t('addScopeForm.mapLabel')}</TableCell>
              <TableCell>{t('scopesTable.versions')}</TableCell>
              <TableCell>{t('mapsList.actions')}</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {scopes.map((s) => (
              <TableRow key={s.mapUuid}>
                <TableCell>{mapName(s.mapUuid)}</TableCell>
                <TableCell>
                  {s.versions && s.versions.length ? s.versions.join(', ') : t('common.all')}
                </TableCell>
                <TableCell>
                  <Button size="small" color="error" onClick={() => onRemove(s.mapUuid)}>
                    {t('syncRemote.remove')}
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {scopes.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="scopes-table__empty">
          {t('scopesTable.empty')}
        </Typography>
      )}
    </>
  );
}
