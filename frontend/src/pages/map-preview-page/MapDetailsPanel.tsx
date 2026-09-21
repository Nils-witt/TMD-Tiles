import { useState, type FormEvent, type ReactNode } from 'react';
import {
  Box,
  Button,
  Checkbox,
  Divider,
  FormControlLabel,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import type { MapSummary } from '../../api/types.ts';
import { useApi } from '../../hooks/useApi.ts';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import PermissionsPanel from '../../features/maps/PermissionsPanel.tsx';
import { useAuth } from '../../hooks/useAuth.ts';
import { useCurrentPermissions } from '../../hooks/useCurrentPermissions.ts';
import { useMap } from '../../hooks/useMap.ts';
import { useMaps } from '../../hooks/useMaps.ts';
import SyncedMapNotice from '../../features/maps/SyncedMapNotice.tsx';
import { isSyncedMap } from '../../features/maps/syncedMap.ts';

import './MapDetailsPanel.scss';
import VersionsModalContent from '../../features/maps/versions-modal/VersionsModalContent.tsx';
import LayersIcon from '@mui/icons-material/Layers';

export default function MapDetailsPanel() {
  const { map } = useMap();
  const { username } = useAuth();
  const { isAdmin } = useCurrentPermissions();
  if (!map) return null;
  // The server lets only admins and the map's owner manage its permissions.
  const canManagePermissions = isAdmin || map.owner === username;
  // Keyed so that switching to another map starts from a fresh form.
  return (
    <Box className="map-details-panel">
      <MapDetailsForm key={map.uuid} map={map} />
      {canManagePermissions && (
        <>
          <Divider />
          <Section title="Permissions">
            <PermissionsPanel key={map.uuid} map={map} />
          </Section>
        </>
      )}
    </Box>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Box component="section" className="map-details-panel__section">
      <Typography variant="subtitle1" component="h3" className="map-details-panel__title">
        {title}
      </Typography>
      {children}
    </Box>
  );
}

function MapDetailsForm({ map }: { map: MapSummary }) {
  const api = useApi();
  const { reloadMaps } = useMaps();
  const [name, setName] = useState(map.name);
  const [description, setDescription] = useState(map.description);
  const [currentVersion, setCurrentVersion] = useState(map.currentVersion);
  const [visibleToAll, setVisibleToAll] = useState(map.visibleToAll);
  const [anonymousAllowed, setAnonymousAllowed] = useState(map.anonymousAllowed);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const [versionsOpen, setVersionsOpen] = useState(false);

  const { isAdmin } = useCurrentPermissions();

  // A synced map is overwritten by its next sync, so its details are read-only.
  const readOnly = isSyncedMap(map);

  const dirty =
    name !== map.name ||
    description !== map.description ||
    currentVersion !== map.currentVersion ||
    visibleToAll !== map.visibleToAll ||
    anonymousAllowed !== map.anonymousAllowed;

  const reset = () => {
    setName(map.name);
    setDescription(map.description);
    setCurrentVersion(map.currentVersion);
    setVisibleToAll(map.visibleToAll);
    setAnonymousAllowed(map.anonymousAllowed);
    setError(null);
  };

  const save = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSaving(true);
    try {
      await api.updateMap(map.uuid, {
        name,
        description,
        currentVersion,
        visibleToAll,
        anonymousAllowed,
      });
      await reloadMaps();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Section title="Details">
      <Stack component="form" spacing={2} onSubmit={save}>
        <SyncedMapNotice map={map} />
        <ErrorBanner message={error} />
        <TextField
          label="Name"
          required
          size="small"
          disabled={readOnly}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <TextField
          label="Description (optional)"
          size="small"
          multiline
          minRows={2}
          maxRows={6}
          slotProps={{ htmlInput: { maxLength: 4000 } }}
          disabled={readOnly}
          value={description}
          onChange={(e) => setDescription(e.target.value)}
        />
        <TextField
          label="Current version (optional)"
          size="small"
          disabled={readOnly}
          value={currentVersion}
          onChange={(e) => setCurrentVersion(e.target.value)}
        />
        <FormControlLabel
          control={
            <Checkbox
              checked={visibleToAll}
              disabled={readOnly}
              onChange={(e) => setVisibleToAll(e.target.checked)}
            />
          }
          label="Visible to all"
        />
        <FormControlLabel
          control={
            <Checkbox
              checked={anonymousAllowed}
              disabled={readOnly}
              onChange={(e) => setAnonymousAllowed(e.target.checked)}
            />
          }
          label="Anonymous tile access"
        />
        <Stack direction="row" spacing={1} className="map-details-panel__actions">
          <Button onClick={reset} disabled={readOnly || !dirty || saving}>
            Reset
          </Button>
          <Button type="submit" variant="contained" disabled={readOnly || !dirty || saving}>
            Save
          </Button>
        </Stack>
      </Stack>
      <Tooltip title="Manage versions">
        <Button aria-label="Manage versions" onClick={() => setVersionsOpen(true)}>
          <LayersIcon /> Manage versions
        </Button>
      </Tooltip>
      {versionsOpen && (
        <VersionsModalContent
          map={map}
          isAdmin={isAdmin}
          onClose={() => setVersionsOpen(false)}
          onUploaded={() => void reloadMaps()}
        />
      )}
    </Section>
  );
}
