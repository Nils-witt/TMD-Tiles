import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router';
import {
  Button,
  MenuItem,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TableSortLabel,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import type { MapSummary } from '../api/types.ts';
import { useMaps } from '../hooks/useMaps.ts';
import { useCurrentPermissions } from '../hooks/useCurrentPermissions.ts';
import MapFormModal from '../features/maps/MapFormModal.tsx';
import MapRow from './maps-list-page/MapRow.tsx';
import './MapsListPage.scss';

type SortKey = 'name' | 'currentVersion' | 'owner' | 'createdAt' | 'updatedAt';
type SortDirection = 'asc' | 'desc';
type VersionFilter = 'all' | 'uploaded' | 'none';

const VERSION_FILTERS: VersionFilter[] = ['all', 'uploaded', 'none'];

function compareMaps(a: MapSummary, b: MapSummary, key: SortKey): number {
  if (key === 'createdAt' || key === 'updatedAt') {
    return Date.parse(a[key]) - Date.parse(b[key]);
  }
  return a[key].localeCompare(b[key], undefined, { numeric: true, sensitivity: 'base' });
}

export default function MapsListPage() {
  const { maps, reloadMaps } = useMaps();
  const { isAdmin, canCreate, loading: permissionsLoading } = useCurrentPermissions();
  const [createOpen, setCreateOpen] = useState(false);

  const COLUMNS: { key: SortKey; label: string }[] = [
    { key: 'name', label: 'Name' },
    { key: 'currentVersion', label: 'Version' },
    { key: 'owner', label: 'Owner' },
    { key: 'createdAt', label: 'Created' },
    { key: 'updatedAt', label: 'Updated' },
  ];

  // Filters and sort live in the URL (?q=&owner=&version=&sort=&dir=, defaults
  // omitted), so reload, back and shared links keep the view.
  const [searchParams, setSearchParams] = useSearchParams();
  const ownerFilter = searchParams.get('owner') ?? '';
  const versionParam = searchParams.get('version');
  const versionFilter: VersionFilter = VERSION_FILTERS.find((v) => v === versionParam) ?? 'all';
  const sortParam = searchParams.get('sort');
  const sortKey: SortKey = COLUMNS.find((c) => c.key === sortParam)?.key ?? 'name';
  const sortDirection: SortDirection = searchParams.get('dir') === 'desc' ? 'desc' : 'asc';
  // The search text is kept in state as well so typing never waits on the
  // router; the URL just mirrors it.
  const [searchTerm, setSearchTerm] = useState(() => searchParams.get('q') ?? '');

  const updateParams = (patch: Record<string, string | null>) =>
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        for (const [key, value] of Object.entries(patch)) {
          if (value) next.set(key, value);
          else next.delete(key);
        }
        return next;
      },
      { replace: true },
    );

  const owners = useMemo(
    () => [...new Set(maps.map((m) => m.owner).filter(Boolean))].sort((a, b) => a.localeCompare(b)),
    [maps],
  );
  // The selected owner may disappear after a reload (e.g. ownership transfer).
  const activeOwner = owners.includes(ownerFilter) ? ownerFilter : '';
  const hasActiveFilters = searchTerm !== '' || activeOwner !== '' || versionFilter !== 'all';

  const visibleMaps = useMemo(() => {
    const term = searchTerm.trim().toLowerCase();
    const filtered = maps.filter((m) => {
      if (activeOwner && m.owner !== activeOwner) return false;
      if (versionFilter === 'uploaded' && !m.currentVersion) return false;
      if (versionFilter === 'none' && m.currentVersion) return false;
      if (!term) return true;
      return [
        m.name,
        m.description,
        m.uuid,
        m.owner,
        m.currentVersion,
        m.createdBy,
        m.updatedBy,
      ].some((v) => v?.toLowerCase().includes(term));
    });
    const sign = sortDirection === 'asc' ? 1 : -1;
    return [...filtered].sort(
      (a, b) => sign * compareMaps(a, b, sortKey) || a.name.localeCompare(b.name),
    );
  }, [maps, searchTerm, activeOwner, versionFilter, sortKey, sortDirection]);

  const clearFilters = () => {
    setSearchTerm('');
    updateParams({ q: null, owner: null, version: null });
  };

  const handleSort = (key: SortKey) => {
    if (key === sortKey) {
      updateParams({ dir: sortDirection === 'asc' ? 'desc' : null });
    } else {
      updateParams({ sort: key === 'name' ? null : key, dir: null });
    }
  };

  return (
    <>
      <Paper className="maps-list-page">
        <Stack direction="row" className="maps-list-page__header">
          <Typography variant="h6" component="h2">
            Maps
          </Typography>
          {/* A disabled button gets no pointer or focus events, so the tooltip
              sits on a focusable wrapper. No hint while permissions load: the
              button is only briefly disabled then, not refused. */}
          <Tooltip
            title={
              canCreate || permissionsLoading
                ? ''
                : 'You don’t have permission to create maps. Ask an administrator for the “Create maps” permission.'
            }
          >
            <span tabIndex={canCreate || permissionsLoading ? undefined : 0}>
              <Button variant="contained" disabled={!canCreate} onClick={() => setCreateOpen(true)}>
                Create map
              </Button>
            </span>
          </Tooltip>
        </Stack>
        <Stack direction="row" spacing={2} useFlexGap className="maps-list-page__filters">
          <TextField
            size="small"
            label="Search"
            placeholder="Name, description, UUID, owner, version…"
            value={searchTerm}
            onChange={(e) => {
              setSearchTerm(e.target.value);
              updateParams({ q: e.target.value });
            }}
            className="maps-list-page__search"
          />
          <TextField
            select
            size="small"
            label="Owner"
            value={activeOwner}
            onChange={(e) => updateParams({ owner: e.target.value })}
            className="maps-list-page__filter"
            slotProps={{ select: { displayEmpty: true }, inputLabel: { shrink: true } }}
          >
            <MenuItem value="">All owners</MenuItem>
            {owners.map((o) => (
              <MenuItem key={o} value={o}>
                {o}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            size="small"
            label="Version"
            value={versionFilter}
            onChange={(e) =>
              updateParams({ version: e.target.value === 'all' ? null : e.target.value })
            }
            className="maps-list-page__filter"
          >
            <MenuItem value="all">All maps</MenuItem>
            <MenuItem value="uploaded">Has uploaded version</MenuItem>
            <MenuItem value="none">No uploaded version</MenuItem>
          </TextField>
          {hasActiveFilters && <Button onClick={clearFilters}>Clear</Button>}
        </Stack>
        <TableContainer className="maps-list-page__table">
          <Table stickyHeader size="small">
            <TableHead>
              <TableRow>
                {COLUMNS.map(({ key, label }) => (
                  <TableCell key={key} sortDirection={sortKey === key ? sortDirection : false}>
                    <TableSortLabel
                      active={sortKey === key}
                      direction={sortKey === key ? sortDirection : 'asc'}
                      onClick={() => handleSort(key)}
                    >
                      {label}
                    </TableSortLabel>
                  </TableCell>
                ))}
                <TableCell>Actions</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {visibleMaps.map((m) => (
                <MapRow key={m.uuid} map={m} isAdmin={isAdmin} onReload={reloadMaps} />
              ))}
            </TableBody>
          </Table>
        </TableContainer>
        {visibleMaps.length === 0 && (
          <Typography variant="body2" color="text.secondary" className="maps-list-page__empty">
            {maps.length === 0 ? 'No maps yet.' : 'No maps match your filters.'}
          </Typography>
        )}
      </Paper>
      <MapFormModal
        open={createOpen}
        map={null}
        onClose={() => setCreateOpen(false)}
        onSaved={reloadMaps}
      />
    </>
  );
}
