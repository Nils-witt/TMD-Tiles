import { useState, type FormEvent } from 'react';
import { Button, Stack, TextField, Typography } from '@mui/material';
import { useApi } from '../../hooks/useApi';
import type { MapSummary } from '../../api/types';
import Modal from '../../components/Modal';
import ErrorBanner from '../../components/ErrorBanner';
import './MapFormModal.scss';

/** Asks for a name and copies the map under it. Mount it only while open, so
 * every opening starts from a fresh form. */
export default function CopyMapDialog({
  map,
  onClose,
  onCopied,
}: {
  map: MapSummary;
  onClose: () => void;
  onCopied: () => void | Promise<void>;
}) {
  const api = useApi();
  const [name, setName] = useState(`${map.name} (copy)`);
  const [error, setError] = useState<string | null>(null);
  const [copying, setCopying] = useState(false);

  const copy = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setCopying(true);
    try {
      await api.copyMap(map.uuid, name);
      await onCopied();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setCopying(false);
    }
  };

  return (
    <Modal open title={`Copy map — ${map.name}`} onClose={copying ? () => undefined : onClose}>
      <Stack component="form" spacing={2} onSubmit={copy} className="map-form-modal__form">
        <Typography variant="body2" color="text.secondary">
          Creates a new map that you own, with the versions you can see and their geo objects,
          layers and aliases. Permissions are copied too if you own the map or are an admin.
        </Typography>
        <ErrorBanner message={error} />
        <TextField
          label="Name"
          required
          autoFocus
          size="small"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <Stack direction="row" spacing={1} className="map-form-modal__actions">
          <Button onClick={onClose} disabled={copying}>
            Cancel
          </Button>
          <Button type="submit" variant="contained" disabled={copying || !name.trim()}>
            {copying ? 'Copying…' : 'Copy'}
          </Button>
        </Stack>
      </Stack>
    </Modal>
  );
}
