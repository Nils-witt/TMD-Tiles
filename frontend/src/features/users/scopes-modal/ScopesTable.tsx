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
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Map</TableCell>
              <TableCell>Versions</TableCell>
              <TableCell>Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {scopes.map((s) => (
              <TableRow key={s.mapUuid}>
                <TableCell>{mapName(s.mapUuid)}</TableCell>
                <TableCell>
                  {s.versions && s.versions.length ? s.versions.join(', ') : 'All'}
                </TableCell>
                <TableCell>
                  <Button size="small" color="error" onClick={() => onRemove(s.mapUuid)}>
                    Remove
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {scopes.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="scopes-table__empty">
          No scope restrictions — this key can access every map its user can.
        </Typography>
      )}
    </>
  );
}
