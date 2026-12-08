import { useState, type FormEvent } from 'react';
import { Button, Checkbox, FormControlLabel, Stack, Tab, Tabs, TextField } from '@mui/material';
import { useApi } from '../../hooks/useApi';
import { useAddressServerAvailable } from '../../hooks/useAddressServer';
import type { MapSummary } from '../../api/types';
import Modal from '../../components/Modal';
import ErrorBanner from '../../components/ErrorBanner';
import PermissionsPanel from './PermissionsPanel';
import AliasesPanel from './aliases-panel/AliasesPanel';
import './MapFormModal.scss';

type TabKey = 'details' | 'permissions' | 'aliases';

export default function MapFormModal({
  open,
  map,
  onClose,
  onSaved,
}: {
  open: boolean;
  /** null creates a new map; a MapSummary edits that map. */
  map: MapSummary | null;
  onClose: () => void;
  onSaved: () => void | Promise<void>;
}) {
  const api = useApi();
  const [tab, setTab] = useState<TabKey>('details');
  const [name, setName] = useState(map?.name ?? '');
  const [description, setDescription] = useState(map?.description ?? '');
  const [currentVersion, setCurrentVersion] = useState(map?.currentVersion ?? '');
  const [visibleToAll, setVisibleToAll] = useState(map?.visibleToAll ?? false);
  const [anonymousAllowed, setAnonymousAllowed] = useState(map?.anonymousAllowed ?? false);
  const [addressSyncEnabled, setAddressSyncEnabled] = useState(map?.addressSyncEnabled ?? false);
  const addressServerAvailable = useAddressServerAvailable();
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  // Reset the form whenever the modal is (re)opened or pointed at another map.
  const [prevOpen, setPrevOpen] = useState(open);
  const [prevMap, setPrevMap] = useState(map);
  if (open !== prevOpen || map !== prevMap) {
    setPrevOpen(open);
    setPrevMap(map);
    if (open) {
      setTab('details');
      setError(null);
      setName(map?.name ?? '');
      setDescription(map?.description ?? '');
      setCurrentVersion(map?.currentVersion ?? '');
      setVisibleToAll(map?.visibleToAll ?? false);
      setAnonymousAllowed(map?.anonymousAllowed ?? false);
      setAddressSyncEnabled(map?.addressSyncEnabled ?? false);
    }
  }

  const save = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSaving(true);
    try {
      const input = { name, description, currentVersion, visibleToAll, anonymousAllowed };
      // Address sync is only offered on existing maps, which have geo objects to push.
      if (map) await api.updateMap(map.uuid, { ...input, addressSyncEnabled });
      else await api.createMap(input);
      await onSaved();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal open={open} title={map ? `Edit map — ${map.name}` : 'Create map'} onClose={onClose}>
      {map && (
        <Tabs value={tab} onChange={(_, v: TabKey) => setTab(v)} className="map-form-modal__tabs">
          <Tab value="details" label="Details" />
          <Tab value="permissions" label="Permissions" />
          <Tab value="aliases" label="Aliases" />
        </Tabs>
      )}
      {tab === 'details' && (
        <Stack component="form" spacing={2} onSubmit={save} className="map-form-modal__form">
          <ErrorBanner message={error} />
          <TextField
            label="Name"
            required
            autoFocus
            size="small"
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
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
          <TextField
            label="Current version (optional)"
            size="small"
            value={currentVersion}
            onChange={(e) => setCurrentVersion(e.target.value)}
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={visibleToAll}
                onChange={(e) => setVisibleToAll(e.target.checked)}
              />
            }
            label="Visible to all"
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={anonymousAllowed}
                onChange={(e) => setAnonymousAllowed(e.target.checked)}
              />
            }
            label="Anonymous tile access"
          />
          {map && addressServerAvailable && (
            <FormControlLabel
              control={
                <Checkbox
                  checked={addressSyncEnabled}
                  onChange={(e) => setAddressSyncEnabled(e.target.checked)}
                />
              }
              label="Sync geo objects to the address server"
            />
          )}
          <Stack direction="row" spacing={1} className="map-form-modal__actions">
            <Button onClick={onClose}>Cancel</Button>
            <Button type="submit" variant="contained" disabled={saving}>
              {map ? 'Save' : 'Create'}
            </Button>
          </Stack>
        </Stack>
      )}
      {map && tab === 'permissions' && <PermissionsPanel map={map} />}
      {map && tab === 'aliases' && <AliasesPanel map={map} />}
    </Modal>
  );
}
