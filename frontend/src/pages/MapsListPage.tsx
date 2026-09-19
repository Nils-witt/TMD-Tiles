import { useState } from 'react';
import {
  Box,
  Button,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import { useMaps } from '../features/maps/useMaps.ts';
import { useCurrentPermissions } from '../auth/useCurrentPermissions.ts';
import MapFormModal from '../features/maps/MapFormModal.tsx';
import MapRow from './maps-list-page/MapRow.tsx';
import './MapsListPage.scss';

export default function MapsListPage() {
  const { maps, reloadMaps } = useMaps();
  const { isAdmin } = useCurrentPermissions();
  const [createOpen, setCreateOpen] = useState(false);

  return (
    <Box>
      <Paper className="maps-list-page">
        <Stack direction="row" className="maps-list-page__header">
          <Typography variant="h6" component="h2">
            Maps
          </Typography>
          <Button variant="contained" onClick={() => setCreateOpen(true)}>
            Create map
          </Button>
        </Stack>
        <TableContainer>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>Version</TableCell>
                <TableCell>Owner</TableCell>
                <TableCell>Created</TableCell>
                <TableCell>Updated</TableCell>
                <TableCell>Actions</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {maps.map((m) => (
                <MapRow key={m.uuid} m={m} isAdmin={isAdmin} onReload={reloadMaps} />
              ))}
            </TableBody>
          </Table>
        </TableContainer>
        {maps.length === 0 && (
          <Typography variant="body2" color="text.secondary" className="maps-list-page__empty">
            No maps yet.
          </Typography>
        )}
        <Typography variant="body2" color="text.secondary" className="maps-list-page__note">
          Maps are private by default — only admins, the owner, and users granted access under
          "Permissions" can see them, unless "Public" is checked. "Anonymous" separately controls
          whether tile files (<code>/maps/&lt;uuid&gt;/version/&lt;version&gt;/...</code>) can be
          fetched without signing in at all, regardless of "Public".
        </Typography>
      </Paper>
      <MapFormModal
        open={createOpen}
        map={null}
        onClose={() => setCreateOpen(false)}
        onSaved={reloadMaps}
      />
    </Box>
  );
}
