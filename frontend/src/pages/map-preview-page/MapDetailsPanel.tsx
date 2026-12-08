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
import type { AddressSyncState, MapSummary } from '../../api/types.ts';
import { useAddressServerAvailable, useMapDetail } from '../../hooks/useAddressServer.ts';
import { fmtDate } from '../../lib/format.ts';
import { useApi } from '../../hooks/useApi.ts';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import PermissionsPanel from '../../features/maps/PermissionsPanel.tsx';
import TransferOwnerPanel from '../../features/maps/TransferOwnerPanel.tsx';
import { useCurrentPermissions } from '../../hooks/useCurrentPermissions.ts';
import { useMap } from '../../hooks/useMap.ts';
import { useMaps } from '../../hooks/useMaps.ts';
import SyncedMapNotice from '../../features/maps/SyncedMapNotice.tsx';
import { isSyncedMap } from '../../features/maps/syncedMap.ts';

import './MapDetailsPanel.scss';
import VersionsModalContent from '../../features/maps/versions-modal/VersionsModalContent.tsx';
import SymbolIcon from '@/components/symbols/SymbolIcon';

export default function MapDetailsPanel() {
  const { map } = useMap();
  const { username, isAdmin } = useCurrentPermissions();
  const { reloadMaps } = useMaps();
  if (!map) return null;
  // The server lets only admins and the map's owner manage its permissions
  // and transfer it to another owner.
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
          <Divider />
          <Section title="Owner">
            <TransferOwnerPanel key={map.uuid} map={map} onSaved={reloadMaps} />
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
  const [addressSyncEnabled, setAddressSyncEnabled] = useState(map.addressSyncEnabled);
  const addressServerAvailable = useAddressServerAvailable();
  const detail = useMapDetail(map.uuid, addressServerAvailable && map.addressSyncEnabled);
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
    anonymousAllowed !== map.anonymousAllowed ||
    addressSyncEnabled !== map.addressSyncEnabled;

  const reset = () => {
    setName(map.name);
    setDescription(map.description);
    setCurrentVersion(map.currentVersion);
    setVisibleToAll(map.visibleToAll);
    setAnonymousAllowed(map.anonymousAllowed);
    setAddressSyncEnabled(map.addressSyncEnabled);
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
        addressSyncEnabled,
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
        {addressServerAvailable && (
          <FormControlLabel
            control={
              <Checkbox
                checked={addressSyncEnabled}
                disabled={readOnly}
                onChange={(e) => setAddressSyncEnabled(e.target.checked)}
              />
            }
            label="Sync geo objects to the address server"
          />
        )}
        {addressServerAvailable && map.addressSyncEnabled && (
          <AddressSyncStatus state={detail?.addressSync} />
        )}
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
          <SymbolIcon name="layers" /> Manage versions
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

/** The outcome of the map's last push to the address server. */
function AddressSyncStatus({ state }: { state: AddressSyncState | undefined }) {
  if (!state) {
    return (
      <Typography variant="body2" color="text.secondary">
        Waiting for the first sync to the address server…
      </Typography>
    );
  }
  const failed = state.status === 'error';
  return (
    <Box>
      <Typography variant="body2" color={failed ? 'error' : 'text.secondary'}>
        {failed
          ? `Sync to the address server failed at ${fmtDate(state.lastSyncAt)}.`
          : `Synced to the address server at ${fmtDate(state.lastSyncAt)}: ${state.synced} geo objects, ${state.skipped} skipped.`}
      </Typography>
      {state.message && (
        <Typography variant="caption" color={failed ? 'error' : 'warning.main'}>
          {state.message}
        </Typography>
      )}
    </Box>
  );
}
