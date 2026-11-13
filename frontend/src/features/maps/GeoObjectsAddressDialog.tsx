import { type FormEvent, useState } from 'react';
import { Button, Stack, TextField, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { Address, GeoObject } from '../../api/types';
import { formatHouseNumber } from '../../lib/address';
import AddressStreetField from './AddressStreetField';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import './GeoObjectDialog.scss';

export type AddressPatch = Pick<
  GeoObject,
  'street' | 'housenumber' | 'postcode' | 'city' | 'cityDistrict'
>;

const FIELD_KEYS: (keyof AddressPatch)[] = [
  'street',
  'housenumber',
  'postcode',
  'city',
  'cityDistrict',
];

const FIELD_LABEL_KEYS: Record<keyof AddressPatch, string> = {
  street: 'geoObjectsAddressDialog.streetLabel',
  housenumber: 'geoObjectsAddressDialog.housenumberLabel',
  postcode: 'geoObjectsAddressDialog.postcodeLabel',
  city: 'geoObjectsAddressDialog.cityLabel',
  cityDistrict: 'geoObjectsAddressDialog.cityDistrictLabel',
};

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
  const { t } = useTranslation();
  const [values, setValues] = useState<Record<keyof AddressPatch, string>>({
    street: '',
    housenumber: '',
    postcode: '',
    city: '',
    cityDistrict: '',
  });
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const selectAddress = (address: Address) =>
    setValues({
      street: address.street,
      housenumber: formatHouseNumber(address),
      postcode: address.postcode ?? '',
      city: address.city,
      cityDistrict: address.district,
    });

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    // Empty fields are left out, so they keep each object's current value.
    const patch: Partial<AddressPatch> = {};
    for (const key of FIELD_KEYS) {
      const value = values[key].trim();
      if (value) patch[key] = value;
    }
    if (Object.keys(patch).length === 0) {
      setError(t('geoObjectsAddressDialog.emptyFieldError'));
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
        {t('geoObjectsAddressDialog.description', { count })}
      </Typography>
      {FIELD_KEYS.map((key) =>
        key === 'street' ? (
          <AddressStreetField
            key={key}
            label={t(FIELD_LABEL_KEYS[key])}
            value={values.street}
            onChange={(street) => setValues((prev) => ({ ...prev, street }))}
            onSelect={selectAddress}
          />
        ) : (
          <TextField
            key={key}
            label={t(FIELD_LABEL_KEYS[key])}
            size="small"
            value={values[key]}
            onChange={(e) => setValues((prev) => ({ ...prev, [key]: e.target.value }))}
          />
        ),
      )}
      <Stack direction="row" spacing={1} className="geo-object-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" variant="contained" disabled={submitting}>
          {t('common.apply')}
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
  const { t } = useTranslation();
  return (
    <Modal open={open} title={t('geoObjectsAddressDialog.title')} onClose={onClose}>
      <AddressForm count={count} onClose={onClose} onSubmit={onSubmit} />
    </Modal>
  );
}
