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
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Alias</TableCell>
              <TableCell>Version</TableCell>
              <TableCell>Updated</TableCell>
              <TableCell>Actions</TableCell>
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
                    {`by ${a.updatedBy}`}
                  </Typography>
                </TableCell>
                <TableCell>
                  <Button size="small" color="error" onClick={() => onRemove(a.alias)}>
                    Delete
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {aliases.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="aliases-table__empty">
          No aliases yet.
        </Typography>
      )}
    </>
  );
}
