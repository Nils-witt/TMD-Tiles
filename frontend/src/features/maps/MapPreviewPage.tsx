import { Link, useParams } from 'react-router-dom';
import { Box, Button, Paper, Stack, Typography } from '@mui/material';
import { useMaps } from './MapsContext';
import MapCanvas from './MapCanvas';

export default function MapPreviewPage() {
  const { uuid } = useParams<{ uuid: string }>();
  const { maps } = useMaps();
  const map = maps.find((m) => m.uuid === uuid);

  if (!map || !map.currentVersion) {
    return (
      <Paper sx={{ p: 3 }}>
        <Typography variant="body2" color="text.secondary">
          {!map ? (maps.length === 0 ? 'Loading…' : 'Map not found.') : 'No uploaded version yet.'}
        </Typography>
        <Button component={Link} to="/ui/maps" size="small" sx={{ mt: 2 }}>
          Back to maps
        </Button>
      </Paper>
    );
  }

  return (
    <Paper sx={{ p: 3 }}>
      <Stack direction="row" sx={{ alignItems: 'center', justifyContent: 'space-between', mb: 2 }}>
        <Typography variant="h6" component="h2">
          {map.name} — v{map.currentVersion}
        </Typography>
        <Button component={Link} to="/ui/maps" size="small">
          Back to maps
        </Button>
      </Stack>
      <Box
        sx={{
          display: 'flex',
          flexDirection: 'column',
          height: 'calc(100vh - 240px)',
          minHeight: 400,
        }}
      >
        <MapCanvas
          key={`${map.uuid}/${map.currentVersion}`}
          mapUuid={map.uuid}
          version={map.currentVersion}
        />
      </Box>
    </Paper>
  );
}
