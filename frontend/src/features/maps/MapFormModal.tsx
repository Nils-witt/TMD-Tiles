import { useState, type FormEvent } from 'react';
import { Button, Checkbox, FormControlLabel, Stack, Tab, Tabs, TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
import { useApi } from '../../hooks/useApi';
import type { MapSummary } from '../../api/types';
import Modal from '../../components/Modal';
import ErrorBanner from '../../components/ErrorBanner';
import PermissionsPanel from './PermissionsPanel';
import AliasesPanel from './aliases-panel/AliasesPanel';
import TransferOwnerPanel from './TransferOwnerPanel';
import './MapFormModal.scss';

type TabKey = 'details' | 'permissions' | 'aliases' | 'transfer';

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
  const { t } = useTranslation();
  const api = useApi();
  const [tab, setTab] = useState<TabKey>('details');
  const [name, setName] = useState(map?.name ?? '');
  const [description, setDescription] = useState(map?.description ?? '');
  const [currentVersion, setCurrentVersion] = useState(map?.currentVersion ?? '');
  const [visibleToAll, setVisibleToAll] = useState(map?.visibleToAll ?? false);
  const [anonymousAllowed, setAnonymousAllowed] = useState(map?.anonymousAllowed ?? false);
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
    }
  }

  const save = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSaving(true);
    try {
      const input = { name, description, currentVersion, visibleToAll, anonymousAllowed };
      if (map) await api.updateMap(map.uuid, input);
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
    <Modal
      open={open}
      title={map ? t('mapFormModal.editTitle', { name: map.name }) : t('mapFormModal.createTitle')}
      onClose={onClose}
    >
      {map && (
        <Tabs value={tab} onChange={(_, v: TabKey) => setTab(v)} className="map-form-modal__tabs">
          <Tab value="details" label={t('mapFormModal.tabs.details')} />
          <Tab value="permissions" label={t('mapFormModal.tabs.permissions')} />
          <Tab value="aliases" label={t('mapFormModal.tabs.aliases')} />
          <Tab value="transfer" label={t('mapFormModal.tabs.transfer')} />
        </Tabs>
      )}
      {tab === 'details' && (
        <Stack component="form" spacing={2} onSubmit={save} className="map-form-modal__form">
          <ErrorBanner message={error} />
          <TextField
            label={t('mapDetails.nameLabel')}
            required
            autoFocus
            size="small"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <TextField
            label={t('mapDetails.descriptionLabel')}
            size="small"
            multiline
            minRows={2}
            maxRows={6}
            slotProps={{ htmlInput: { maxLength: 4000 } }}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
          <TextField
            label={t('mapDetails.currentVersionLabel')}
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
            label={t('mapDetails.visibleToAll')}
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={anonymousAllowed}
                onChange={(e) => setAnonymousAllowed(e.target.checked)}
              />
            }
            label={t('mapDetails.anonymousAccess')}
          />
          <Stack direction="row" spacing={1} className="map-form-modal__actions">
            <Button onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" variant="contained" disabled={saving}>
              {map ? t('common.save') : t('common.create')}
            </Button>
          </Stack>
        </Stack>
      )}
      {map && tab === 'permissions' && <PermissionsPanel map={map} />}
      {map && tab === 'aliases' && <AliasesPanel map={map} />}
      {map && tab === 'transfer' && <TransferOwnerPanel map={map} onSaved={onSaved} />}
    </Modal>
  );
}
