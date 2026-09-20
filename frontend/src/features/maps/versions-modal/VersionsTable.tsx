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
import type { MapVersion } from '../../../api/types';
import { fmtDate } from '../../../lib/format';
import './VersionsTable.scss';

export default function VersionsTable({
  versions,
  currentVersion,
  isAdmin,
  onDownload,
  onDelete,
}: {
  versions: MapVersion[];
  currentVersion: string;
  isAdmin: boolean;
  onDownload: (version: string) => void;
  onDelete: (version: string) => void;
}) {
  return (
    <>
      <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Version</TableCell>
              <TableCell>Created</TableCell>
              {isAdmin && <TableCell>Actions</TableCell>}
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
                    by {v.createdBy}
                  </Typography>
                </TableCell>
                {isAdmin && (
                  <TableCell>
                    <Button size="small" onClick={() => onDownload(v.version)}>
                      Download
                    </Button>
                    <Tooltip
                      title={
                        v.version === currentVersion ? 'The current version cannot be deleted' : ''
                      }
                    >
                      <span>
                        <Button
                          size="small"
                          color="error"
                          disabled={v.version === currentVersion}
                          onClick={() => onDelete(v.version)}
                        >
                          Delete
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
          No versions uploaded yet.
        </Typography>
      )}
    </>
  );
}
