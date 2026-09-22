import { useState } from 'react';
import { Link } from 'react-router-dom';
import { Chip, IconButton, Stack, TableCell, TableRow, Tooltip, Typography } from '@mui/material';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import SyncIcon from '@mui/icons-material/Sync';
import VisibilityIcon from '@mui/icons-material/Visibility';
import VpnKeyOffIcon from '@mui/icons-material/VpnKeyOff';
import { useTranslation } from 'react-i18next';
import { useApi } from '../../hooks/useApi.ts';
import type { MapSummary } from '../../api/types.ts';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import { useConfirm } from '../../hooks/useConfirm.ts';
import { fmtDate } from '../../lib/format.ts';
import './MapRow.scss';
import DeleteIcon from '@mui/icons-material/Delete';
import { ROUTES } from '../../routes.ts';
import CopyMapDialog from '../../features/maps/CopyMapDialog.tsx';
import { isSyncedMap, syncSourceLabel } from '../../features/maps/syncedMap.ts';

export default function MapRow({
  map,
  onReload,
}: {
  map: MapSummary;
  isAdmin: boolean;
  onReload: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const confirm = useConfirm();
  const [error, setError] = useState<string | null>(null);
  const [copyOpen, setCopyOpen] = useState(false);

  const deleteMap = async () => {
    const ok = await confirm({
      title: t('mapRow.deleteMapTitle'),
      message: t('mapRow.deleteMapMessage', { name: map.name }),
      confirmLabel: t('common.delete'),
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
          <Stack direction={'column'} spacing={1}>
            <Typography>{map.name}</Typography>
            <Stack direction={'row'}>
              {isSyncedMap(map) && (
                <Chip
                  size="small"
                  variant="outlined"
                  icon={<SyncIcon />}
                  label={t('mapRow.syncedFrom', { source: syncSourceLabel(map) })}
                />
              )}
              {map.visibleToAll && (
                <Tooltip title={t('mapRow.visibleToAll')}>
                  <VisibilityIcon fontSize="small" />
                </Tooltip>
              )}
              {map.anonymousAllowed && (
                <Tooltip title={t('mapRow.anonymousAccessAllowed')}>
                  <VpnKeyOffIcon fontSize="small" />
                </Tooltip>
              )}
            </Stack>
            <Typography
              variant="body2"
              color="text.secondary"
              sx={{
                display: '-webkit-box',
                WebkitLineClamp: 2,
                WebkitBoxOrient: 'vertical',
                overflow: 'hidden',
                whiteSpace: 'pre-line',
              }}
            >
              {map.description}
            </Typography>
          </Stack>
        </TableCell>
        <TableCell>{map.currentVersion || '-'}</TableCell>
        <TableCell>{map.owner}</TableCell>
        <TableCell>
          {fmtDate(map.createdAt)}
          <br />
          <Typography variant="caption" color="text.secondary">
            {t('mapRow.by', { name: map.createdBy })}
          </Typography>
        </TableCell>
        <TableCell>
          {fmtDate(map.updatedAt)}
          <br />
          <Typography variant="caption" color="text.secondary">
            {t('mapRow.by', { name: map.updatedBy })}
          </Typography>
        </TableCell>
        <TableCell className="map-row__actions">
          <Stack direction="row" spacing={1} useFlexGap className="map-row__action-buttons">
            <Tooltip title={t('mapRow.view')}>
              <IconButton
                size="small"
                disabled={!map.currentVersion}
                title={!map.currentVersion ? t('mapRow.noUploadedVersionYet') : undefined}
                component={Link}
                to={ROUTES.map(map.uuid)}
              >
                <VisibilityIcon fontSize="inherit" />
              </IconButton>
            </Tooltip>
            <Tooltip title={t('mapRow.copy')}>
              <IconButton
                size="small"
                aria-label={t('mapRow.copyAria', { name: map.name })}
                onClick={() => setCopyOpen(true)}
              >
                <ContentCopyIcon fontSize="inherit" />
              </IconButton>
            </Tooltip>
            <Tooltip
              title={isSyncedMap(map) ? t('mapRow.deleteSyncedTooltip') : t('mapRow.deleteTooltip')}
            >
              <span>
                <IconButton
                  color={'error'}
                  size="small"
                  disabled={isSyncedMap(map)}
                  onClick={deleteMap}
                >
                  <DeleteIcon fontSize="inherit" />
                </IconButton>
              </span>
            </Tooltip>
          </Stack>
          <ErrorBanner message={error} />
        </TableCell>
      </TableRow>
      {copyOpen && (
        <CopyMapDialog map={map} onClose={() => setCopyOpen(false)} onCopied={onReload} />
      )}
    </>
  );
}
