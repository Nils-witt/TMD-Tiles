import { type FormEvent, useState } from 'react';
import { Button, Stack, TextField, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import { layerNameError } from './layerName';
import './GeoObjectDialog.scss';

/** Mounted by the modal only while it is open, so it starts from `initialName` each time. */
function LayerForm({
  initialName,
  existingNames,
  colorFor,
  onClose,
  onSubmit,
}: {
  initialName: string;
  existingNames: readonly string[];
  colorFor: (name: string) => string;
  onClose: () => void;
  onSubmit: (name: string, color: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState(initialName);
  // Until the user picks one, the color follows the name: a layer that is
  // replaced keeps its color.
  const [pickedColor, setPickedColor] = useState<string | null>(null);
  const color = pickedColor ?? colorFor(name);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const nameError = layerNameError(name, t);
  const replaces = !nameError && existingNames.includes(name);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (nameError) return;
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit(name, color);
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
        label={t('layerDialog.nameLabel')}
        size="small"
        autoFocus
        value={name}
        onChange={(e) => setName(e.target.value)}
        error={!!name && !!nameError}
        helperText={name ? nameError : undefined}
      />
      <TextField
        label={t('layerDialog.colorLabel')}
        type="color"
        size="small"
        value={color}
        onChange={(e) => setPickedColor(e.target.value)}
      />
      {replaces && (
        <Typography variant="body2" color="warning.main">
          {t('layerDialog.replaceWarning')}
        </Typography>
      )}
      <Stack direction="row" spacing={1} className="geo-object-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" variant="contained" disabled={submitting || !!nameError}>
          {replaces ? t('layerDialog.replace') : t('common.add')}
        </Button>
      </Stack>
    </Stack>
  );
}

/** Asks for the name and color of a GeoJSON layer about to be added to the
 * version. `colorFor` gives the color a layer of that name starts with. */
export default function LayerDialog({
  open,
  initialName,
  existingNames,
  colorFor,
  onClose,
  onSubmit,
}: {
  open: boolean;
  initialName: string;
  existingNames: readonly string[];
  colorFor: (name: string) => string;
  onClose: () => void;
  onSubmit: (name: string, color: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <Modal open={open} title={t('layerDialog.title')} onClose={onClose}>
      <LayerForm
        initialName={initialName}
        existingNames={existingNames}
        colorFor={colorFor}
        onClose={onClose}
        onSubmit={onSubmit}
      />
    </Modal>
  );
}
