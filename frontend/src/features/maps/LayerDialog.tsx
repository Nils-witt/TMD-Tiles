import { type FormEvent, useState } from 'react';
import { Button, Stack, TextField, Typography } from '@mui/material';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import { layerNameError } from './layerName';
import './GeoObjectDialog.scss';

/** Mounted by the modal only while it is open, so it starts from `initialName` each time. */
function LayerForm({
  initialName,
  existingNames,
  onClose,
  onSubmit,
}: {
  initialName: string;
  existingNames: readonly string[];
  onClose: () => void;
  onSubmit: (name: string) => Promise<void>;
}) {
  const [name, setName] = useState(initialName);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const nameError = layerNameError(name);
  const replaces = !nameError && existingNames.includes(name);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (nameError) return;
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit(name);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setSubmitting(false);
    }
  };

  return (
    <Stack component="form" spacing={2} className="geo-object-dialog__form" onSubmit={handleSubmit}>
      <ErrorBanner message={error} />
      <TextField
        label="Layer name"
        size="small"
        autoFocus
        value={name}
        onChange={(e) => setName(e.target.value)}
        error={!!name && !!nameError}
        helperText={name ? nameError : undefined}
      />
      {replaces && (
        <Typography variant="body2" color="warning.main">
          A layer with this name exists in this version. Saving replaces its data.
        </Typography>
      )}
      <Stack direction="row" spacing={1} className="geo-object-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          Cancel
        </Button>
        <Button type="submit" variant="contained" disabled={submitting || !!nameError}>
          {replaces ? 'Replace' : 'Add'}
        </Button>
      </Stack>
    </Stack>
  );
}

/** Asks for the name of a GeoJSON layer about to be added to the version. */
export default function LayerDialog({
  open,
  initialName,
  existingNames,
  onClose,
  onSubmit,
}: {
  open: boolean;
  initialName: string;
  existingNames: readonly string[];
  onClose: () => void;
  onSubmit: (name: string) => Promise<void>;
}) {
  return (
    <Modal open={open} title="Add GeoJSON layer" onClose={onClose}>
      <LayerForm
        initialName={initialName}
        existingNames={existingNames}
        onClose={onClose}
        onSubmit={onSubmit}
      />
    </Modal>
  );
}
