import { useState } from 'react';
import { Link } from 'react-router-dom';
import { IconButton, Stack, TableCell, TableRow, Tooltip, Typography } from '@mui/material';
import VisibilityIcon from '@mui/icons-material/Visibility';
import VpnKeyOffIcon from '@mui/icons-material/VpnKeyOff';
import { useApi } from '../../api/useApi.ts';
import type { MapSummary } from '../../api/types.ts';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import { useConfirm } from '../../components/confirm/useConfirm.ts';
import { fmtDate } from '../../lib/format.ts';
import './MapRow.scss';
import DeleteIcon from '@mui/icons-material/Delete';
import { ROUTES } from '../../routes.ts';

export default function MapRow({
  map,
  onReload,
}: {
  map: MapSummary;
  isAdmin: boolean;
  onReload: () => void;
}) {
  const api = useApi();
  const confirm = useConfirm();
  const [error, setError] = useState<string | null>(null);

  const deleteMap = async () => {
    const ok = await confirm({
      title: 'Delete map',
      message: `Delete "${map.name}" and all its versions? This cannot be undone.`,
      confirmLabel: 'Delete',
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await api.deleteMap(map.uuid);
      onReload();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <TableRow>
        <TableCell>
          {map.name}
          <br />
          {map.visibleToAll && <VisibilityIcon fontSize="small" />}
          {map.anonymousAllowed && <VpnKeyOffIcon fontSize="small" />}
          <br />
          <Typography variant="caption" color="text.secondary">
            {map.uuid}
          </Typography>
        </TableCell>
        <TableCell>{map.currentVersion || '-'}</TableCell>
        <TableCell>{map.owner}</TableCell>
        <TableCell>
          {fmtDate(map.createdAt)}
          <br />
          <Typography variant="caption" color="text.secondary">
            by {map.createdBy}
          </Typography>
        </TableCell>
        <TableCell>
          {fmtDate(map.updatedAt)}
          <br />
          <Typography variant="caption" color="text.secondary">
            by {map.updatedBy}
          </Typography>
        </TableCell>
        <TableCell className="map-row__actions">
          <Stack direction="row" spacing={1} useFlexGap className="map-row__action-buttons">
            <Tooltip title="View">
              <IconButton
                size="small"
                disabled={!map.currentVersion}
                title={!map.currentVersion ? 'No uploaded version yet' : undefined}
                component={Link}
                to={ROUTES.map(map.uuid)}
              >
                <VisibilityIcon fontSize="inherit" />
              </IconButton>
            </Tooltip>
            <Tooltip title="Delete">
              <IconButton color={'error'} size="small" onClick={deleteMap}>
                <DeleteIcon fontSize="inherit" />
              </IconButton>
            </Tooltip>
          </Stack>
          <ErrorBanner message={error} />
        </TableCell>
      </TableRow>
    </>
  );
}
