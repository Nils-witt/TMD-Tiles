import {
  Checkbox,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import type { RemoteMap } from '../../../api/types';
import './RemoteMapsTable.scss';

export default function RemoteMapsTable({
  remoteMaps,
  selected,
  onToggle,
}: {
  remoteMaps: RemoteMap[];
  selected: Set<string>;
  onToggle: (uuid: string, checked: boolean) => void;
}) {
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell align="center">Sync</TableCell>
              <TableCell>Name</TableCell>
              <TableCell>UUID</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {remoteMaps.map((m) => (
              <TableRow key={m.uuid}>
                <TableCell align="center" padding="checkbox">
                  <Checkbox
                    checked={selected.has(m.uuid)}
                    onChange={(e) => onToggle(m.uuid, e.target.checked)}
                  />
                </TableCell>
                <TableCell>{m.name}</TableCell>
                <TableCell>
                  <Typography variant="caption" color="text.secondary">
                    {m.uuid}
                  </Typography>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {remoteMaps.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="remote-maps-table__empty">
          No maps visible to this remote's API key.
        </Typography>
      )}
    </>
  );
}
