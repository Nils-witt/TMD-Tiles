import { type FormEvent, useState } from 'react';
import { Button, Stack, TextField, Typography } from '@mui/material';
import type { GeoObject } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import './GeoObjectDialog.scss';

export type AddressPatch = Pick<
  GeoObject,
  'street' | 'housenumber' | 'postcode' | 'city' | 'cityDistrict'
>;

const FIELDS: { key: keyof AddressPatch; label: string }[] = [
  { key: 'street', label: 'Street' },
  { key: 'housenumber', label: 'House no.' },
  { key: 'postcode', label: 'Postcode' },
  { key: 'city', label: 'City' },
  { key: 'cityDistrict', label: 'City district' },
];

/** Mounted by the modal only while it is open, so it starts empty each time. */
function AddressForm({
  count,
  onClose,
  onSubmit,
}: {
  count: number;
  onClose: () => void;
  onSubmit: (patch: Partial<AddressPatch>) => Promise<void>;
}) {
  const [values, setValues] = useState<Record<keyof AddressPatch, string>>({
    street: '',
    housenumber: '',
    postcode: '',
    city: '',
    cityDistrict: '',
  });
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    // Empty fields are left out, so they keep each object's current value.
    const patch: Partial<AddressPatch> = {};
    for (const { key } of FIELDS) {
      const value = values[key].trim();
      if (value) patch[key] = value;
    }
    if (Object.keys(patch).length === 0) {
      setError('Fill in at least one field.');
      return;
    }
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit(patch);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setSubmitting(false);
    }
  };

  return (
    <Stack component="form" spacing={2} className="geo-object-dialog__form" onSubmit={handleSubmit}>
      <ErrorBanner message={error} />
      <Typography variant="body2" color="text.secondary">
        Sets the address of {count} geo object{count === 1 ? '' : 's'}. Empty fields are left
        unchanged.
      </Typography>
      {FIELDS.map(({ key, label }) => (
        <TextField
          key={key}
          label={label}
          size="small"
          value={values[key]}
          onChange={(e) => setValues((prev) => ({ ...prev, [key]: e.target.value }))}
        />
      ))}
      <Stack direction="row" spacing={1} className="geo-object-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          Cancel
        </Button>
        <Button type="submit" variant="contained" disabled={submitting}>
          Apply
        </Button>
      </Stack>
    </Stack>
  );
}

/** Edits the address fields of several geo objects at once. */
export default function GeoObjectsAddressDialog({
  open,
  count,
  onClose,
  onSubmit,
}: {
  open: boolean;
  count: number;
  onClose: () => void;
  onSubmit: (patch: Partial<AddressPatch>) => Promise<void>;
}) {
  return (
    <Modal open={open} title="Edit address" onClose={onClose}>
      <AddressForm count={count} onClose={onClose} onSubmit={onSubmit} />
    </Modal>
  );
}
