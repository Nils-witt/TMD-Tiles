import { useEffect, useState, type FormEvent } from 'react';
import { Button, Stack } from '@mui/material';
import type { GeoObject, MapSummary } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import LocationPickerModal from './LocationPickerModal';
import GeoObjectFormFields from './geo-object-dialog/GeoObjectFormFields';
import { formFromObject, type GeoObjectForm } from './geo-object-dialog/geoObjectForm';
import './GeoObjectDialog.scss';

export default function GeoObjectDialog({
  open,
  map,
  version,
  geoObject,
  onClose,
  onSubmit,
}: {
  open: boolean;
  /** Map and tileset version the picker preview should display tiles for. */
  map: MapSummary;
  version: string;
  /** Omitted for "add", present for "edit". */
  geoObject?: GeoObject;
  onClose: () => void;
  onSubmit: (payload: Partial<GeoObject>) => Promise<void>;
}) {
  const [form, setForm] = useState<GeoObjectForm>(() => formFromObject(geoObject));
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [pickerOpen, setPickerOpen] = useState(false);

  useEffect(() => {
    if (open) {
      setForm(formFromObject(geoObject));
      setError(null);
    }
    // Only reset when the dialog opens, not on every geoObject identity change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const setField = (key: keyof GeoObjectForm, value: string) =>
    setForm((f) => ({ ...f, [key]: value }));

  const handlePick = (latitude: number, longitude: number) => {
    setForm((f) => ({ ...f, latitude: String(latitude), longitude: String(longitude) }));
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit({
        name: form.name,
        externalId: form.externalId,
        latitude: parseFloat(form.latitude),
        longitude: parseFloat(form.longitude),
        street: form.street,
        housenumber: form.housenumber,
        postcode: form.postcode,
        city: form.city,
        cityDistrict: form.cityDistrict,
      });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal open={open} title={geoObject ? 'Edit geo object' : 'Add geo object'} onClose={onClose}>
      <Stack
        component="form"
        spacing={2}
        className="geo-object-dialog__form"
        onSubmit={handleSubmit}
      >
        <ErrorBanner message={error} />
        <GeoObjectFormFields
          form={form}
          onChange={setField}
          onPickOnMap={() => setPickerOpen(true)}
        />
        <Stack direction="row" spacing={1} className="geo-object-dialog__actions">
          <Button onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button type="submit" variant="contained" disabled={submitting}>
            {geoObject ? 'Save' : 'Add'}
          </Button>
        </Stack>
      </Stack>
      <LocationPickerModal
        map={pickerOpen ? map : null}
        version={version}
        initialLatitude={
          Number.isFinite(parseFloat(form.latitude)) ? parseFloat(form.latitude) : undefined
        }
        initialLongitude={
          Number.isFinite(parseFloat(form.longitude)) ? parseFloat(form.longitude) : undefined
        }
        onPick={handlePick}
        onClose={() => setPickerOpen(false)}
      />
    </Modal>
  );
}
