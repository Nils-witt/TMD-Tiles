import { type FormEvent, useState } from 'react';
import { Button, Stack, TextField, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import { layerNameError } from './layerName';
import './GeoObjectDialog.scss';

/** Mounted by the modal only while it is open, so it starts fresh each time. */
function GeoObjectGroupForm({
  existingNames,
  colorFor,
  onClose,
  onSubmit,
}: {
  existingNames: readonly string[];
  colorFor: (name: string) => string;
  onClose: () => void;
  onSubmit: (name: string, color: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState('');
  // Until the user picks one, the color follows the name.
  const [pickedColor, setPickedColor] = useState<string | null>(null);
  const color = pickedColor ?? colorFor(name);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  // Group names follow the same rules as layer names (see layerNameError).
  const nameError = layerNameError(name, t);
  const existing = !nameError && existingNames.includes(name);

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
        label={t('geoObjectGroupDialog.nameLabel')}
        size="small"
        autoFocus
        value={name}
        onChange={(e) => setName(e.target.value)}
        error={!!name && !!nameError}
        helperText={name ? nameError : undefined}
      />
      <TextField
        label={t('geoObjectGroupDialog.colorLabel')}
        type="color"
        size="small"
        value={color}
        onChange={(e) => setPickedColor(e.target.value)}
      />
      {existing && (
        <Typography variant="body2" color="warning.main">
          {t('geoObjectGroupDialog.existsWarning')}
        </Typography>
      )}
      <Stack direction="row" spacing={1} className="geo-object-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" variant="contained" disabled={submitting || !!nameError}>
          {existing ? t('common.save') : t('common.add')}
        </Button>
      </Stack>
    </Stack>
  );
}

/** Asks for the name and color of a new geo object group. Names follow the
 * same rules as layer names, and (also like layers) are the group's
 * identity: there is no rename, only delete and recreate under a new name.
 * `colorFor` gives the color a group of that name starts with. */
export default function GeoObjectGroupDialog({
  open,
  existingNames,
  colorFor,
  onClose,
  onSubmit,
}: {
  open: boolean;
  existingNames: readonly string[];
  colorFor: (name: string) => string;
  onClose: () => void;
  onSubmit: (name: string, color: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <Modal open={open} title={t('geoObjectGroupDialog.addTitle')} onClose={onClose}>
      <GeoObjectGroupForm
        existingNames={existingNames}
        colorFor={colorFor}
        onClose={onClose}
        onSubmit={onSubmit}
      />
    </Modal>
  );
}
