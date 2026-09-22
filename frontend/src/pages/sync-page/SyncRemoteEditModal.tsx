import { useState, type FormEvent } from 'react';
import { Button, Stack } from '@mui/material';
import { useTranslation } from 'react-i18next';
import { useApi } from '../../hooks/useApi';
import type { SyncRemote } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import RemoteFormFields from './RemoteFormFields';
import './SyncRemoteEditModal.scss';
import { parsePollInterval, type RemoteFormValues } from './remoteForm';

/** Mounted only while the modal is open, so it starts from the remote's
 * current values each time. */
function EditForm({
  remote,
  onClose,
  onSaved,
}: {
  remote: SyncRemote;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const [values, setValues] = useState<RemoteFormValues>({
    name: remote.name,
    baseUrl: remote.baseUrl,
    remoteApiKeyId: remote.remoteApiKeyId,
    pollIntervalSec: String(remote.pollIntervalSec),
  });
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const pollIntervalSec = parsePollInterval(values.pollIntervalSec);
    if (pollIntervalSec === null) {
      setError(t('syncRemote.pollIntervalError'));
      return;
    }
    setError(null);
    setSubmitting(true);
    try {
      await api.updateSyncRemote(remote.id, {
        name: values.name,
        baseUrl: values.baseUrl,
        remoteApiKeyId: values.remoteApiKeyId,
        pollIntervalSec,
        enabled: remote.enabled,
        syncAllMaps: remote.syncAllMaps,
        syncNewMaps: remote.syncNewMaps,
        syncGeoObjects: remote.syncGeoObjects,
      });
      onSaved();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setSubmitting(false);
    }
  };

  return (
    <Stack component="form" spacing={2} onSubmit={submit}>
      <ErrorBanner message={error} />
      <RemoteFormFields
        fullWidth
        values={values}
        onChange={(patch) => setValues((v) => ({ ...v, ...patch }))}
      />
      <Stack direction="row" spacing={1} className="sync-remote-edit-modal__actions">
        <Button onClick={onClose} disabled={submitting}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" variant="contained" disabled={submitting}>
          {t('common.save')}
        </Button>
      </Stack>
    </Stack>
  );
}

export default function SyncRemoteEditModal({
  remote,
  onClose,
  onSaved,
}: {
  remote: SyncRemote | null;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Modal
      open={!!remote}
      title={
        remote ? t('syncRemote.editTitle', { name: remote.name }) : t('syncRemote.editTitleDefault')
      }
      onClose={onClose}
    >
      {remote && <EditForm remote={remote} onClose={onClose} onSaved={onSaved} />}
    </Modal>
  );
}
