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
import type { GeoObject } from '../../../api/types';
import GeoObjectRow from '../GeoObjectRow';
import './GeoObjectsTable.scss';

export default function GeoObjectsTable({
  objects,
  selected,
  onToggleSelect,
  onToggleSelectAll,
  onEdit,
  onDelete,
}: {
  objects: GeoObject[];
  selected: Set<string>;
  onToggleSelect: (uuid: string) => void;
  onToggleSelectAll: (checked: boolean) => void;
  onEdit: (object: GeoObject) => void;
  onDelete: (uuid: string) => void;
}) {
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell align="center" padding="checkbox">
                <Checkbox
                  checked={objects.length > 0 && selected.size === objects.length}
                  onChange={(e) => onToggleSelectAll(e.target.checked)}
                />
              </TableCell>
              <TableCell>Name</TableCell>
              <TableCell>External ID</TableCell>
              <TableCell>Latitude</TableCell>
              <TableCell>Longitude</TableCell>
              <TableCell>Street</TableCell>
              <TableCell>House no.</TableCell>
              <TableCell>Postcode</TableCell>
              <TableCell>City</TableCell>
              <TableCell>City district</TableCell>
              <TableCell>Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {objects.map((o) => (
              <GeoObjectRow
                key={o.uuid}
                obj={o}
                selected={selected.has(o.uuid)}
                onToggleSelect={() => onToggleSelect(o.uuid)}
                onEdit={() => onEdit(o)}
                onDelete={() => onDelete(o.uuid)}
              />
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {objects.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="geo-objects-table__empty">
          No geo objects for this version yet.
        </Typography>
      )}
    </>
  );
}
