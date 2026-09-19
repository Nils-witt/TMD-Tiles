import { useState } from 'react';
import { Link } from 'react-router-dom';
import { Button, Stack, TableCell, TableRow, Typography } from '@mui/material';
import VisibilityIcon from '@mui/icons-material/Visibility';
import VpnKeyOffIcon from '@mui/icons-material/VpnKeyOff';
import { useApi } from '../../api/useApi.ts';
import type { MapSummary } from '../../api/types.ts';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import { fmtDate } from '../../lib/format.ts';
import MapFormModal from '../../features/maps/MapFormModal.tsx';
import VersionsModal from '../../features/maps/VersionsModal.tsx';
import './MapRow.scss';

export default function MapRow({
  m,
  isAdmin,
  onReload,
}: {
  m: MapSummary;
  isAdmin: boolean;
  onReload: () => void;
}) {
  const api = useApi();
  const [error, setError] = useState<string | null>(null);
  const [versionsOpen, setVersionsOpen] = useState(false);
  const [editOpen, setEditOpen] = useState(false);

  const deleteMap = async () => {
    if (!confirm('Delete this map and all its versions?')) return;
    setError(null);
    try {
      await api.deleteMap(m.uuid);
      onReload();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <TableRow>
        <TableCell>
          {m.name}
          <br />
          {m.visibleToAll && <VisibilityIcon fontSize="small" />}
          {m.anonymousAllowed && <VpnKeyOffIcon fontSize="small" />}
          <br />
          <Typography variant="caption" color="text.secondary">
            {m.uuid}
          </Typography>
        </TableCell>
        <TableCell>{m.currentVersion || '-'}</TableCell>
        <TableCell>{m.owner}</TableCell>
        <TableCell>
          {fmtDate(m.createdAt)}
          <br />
          <Typography variant="caption" color="text.secondary">
            by {m.createdBy}
          </Typography>
        </TableCell>
        <TableCell>
          {fmtDate(m.updatedAt)}
          <br />
          <Typography variant="caption" color="text.secondary">
            by {m.updatedBy}
          </Typography>
        </TableCell>
        <TableCell className="map-row__actions">
          <Stack direction="row" spacing={1} useFlexGap className="map-row__action-buttons">
            <Button size="small" onClick={() => setEditOpen(true)}>
              Edit
            </Button>
            <Button size="small" onClick={() => setVersionsOpen(true)}>
              Versions
            </Button>
            <Button
              size="small"
              disabled={!m.currentVersion}
              title={!m.currentVersion ? 'No uploaded version yet' : undefined}
              component={Link}
              to={`/ui/maps/${m.uuid}/preview`}
            >
              Preview
            </Button>
            <Button
              size="small"
              disabled={!m.currentVersion}
              title={!m.currentVersion ? 'No uploaded version yet' : undefined}
              component={Link}
              to={`/ui/maps/${m.uuid}/geo-objects`}
            >
              Geo objects
            </Button>
            <Button size="small" color="error" onClick={deleteMap}>
              Delete
            </Button>
          </Stack>
          <ErrorBanner message={error} />
        </TableCell>
      </TableRow>
      <VersionsModal
        map={versionsOpen ? m : null}
        isAdmin={isAdmin}
        onClose={() => setVersionsOpen(false)}
        onUploaded={onReload}
      />
      <MapFormModal open={editOpen} map={m} onClose={() => setEditOpen(false)} onSaved={onReload} />
    </>
  );
}
