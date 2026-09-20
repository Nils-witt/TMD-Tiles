import { type FormEvent, useEffect, useState } from 'react';
import { Button, Stack, TextField } from '@mui/material';
import type { GeoObject } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import LocationPickerModal from './LocationPickerModal';
import './GeoObjectDialog.scss';
import { useMap } from '../../context/MapContext.tsx';

export default function GeoObjectDialog({
  open,
  geoObject,
  onClose,
  onSubmit,
}: {
  open: boolean;
  geoObject: Partial<GeoObject>;
  onClose: () => void;
  onSubmit: (payload: Partial<GeoObject>) => Promise<void>;
}) {
  const { map, selectedVersion: mapVersion } = useMap();

  const [uuid, setUuid] = useState<string | null>(null);
  const [name, setName] = useState<string>('');
  const [externalId, setExternalId] = useState<string>('');
  const [latitude, setLatitude] = useState<number>(NaN);
  const [longitude, setLongitude] = useState<number>(NaN);
  const [street, setStreet] = useState<string>('');
  const [housenumber, setHousenumber] = useState<string>('');
  const [postcode, setPostcode] = useState<string>('');
  const [city, setCity] = useState<string>('');
  const [cityDistrict, setCityDistrict] = useState<string>('');

  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [pickerOpen, setPickerOpen] = useState(false);

  useEffect(() => {
    if (open) {
      setUuid(geoObject.uuid || null);
      console.log(geoObject);
      if (geoObject) {
        setName(geoObject.name || '');
        setExternalId(geoObject.externalId || '');
        setLatitude(geoObject.latitude !== undefined ? geoObject.latitude : NaN);
        setLongitude(geoObject.longitude !== undefined ? geoObject.longitude : NaN);
        setStreet(geoObject.street || '');
        setHousenumber(geoObject.housenumber || '');
        setPostcode(geoObject.postcode || '');
        setCity(geoObject.city || '');
        setCityDistrict(geoObject.cityDistrict || '');
        setError(null);
      }
    }
  }, [open, geoObject]);

  const handlePick = (latitude: number, longitude: number) => {
    setLatitude(latitude);
    setLongitude(longitude);
    setPickerOpen(false);
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit({
        uuid: uuid || undefined,
        name: name,
        externalId: externalId,
        latitude: parseFloat(String(latitude)),
        longitude: parseFloat(String(longitude)),
        street: street,
        housenumber: housenumber,
        postcode: postcode,
        city: city,
        cityDistrict: cityDistrict,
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
        <TextField
          label="Name"
          size="small"
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <TextField
          label="External ID"
          size="small"
          value={externalId}
          onChange={(e) => setExternalId(e.target.value)}
        />
        <Stack direction="row" spacing={2}>
          <TextField
            label="Latitude"
            size="small"
            type="number"
            required
            fullWidth
            slotProps={{ htmlInput: { step: 'any' } }}
            value={latitude}
            onChange={(e) => setLatitude(parseFloat(e.target.value))}
          />
          <TextField
            label="Longitude"
            size="small"
            type="number"
            required
            fullWidth
            slotProps={{ htmlInput: { step: 'any' } }}
            value={longitude}
            onChange={(e) => setLongitude(parseFloat(e.target.value))}
          />
        </Stack>
        <Button
          size="small"
          onClick={() => setPickerOpen(true)}
          className="geo-object-form-fields__pick-on-map"
        >
          Pick on map
        </Button>
        <TextField
          label="Street"
          size="small"
          value={street}
          onChange={(e) => setStreet(e.target.value)}
        />
        <TextField
          label="House no."
          size="small"
          value={housenumber}
          onChange={(e) => setHousenumber(e.target.value)}
        />
        <TextField
          label="Postcode"
          size="small"
          value={postcode}
          onChange={(e) => setPostcode(e.target.value)}
        />
        <TextField
          label="City"
          size="small"
          value={city}
          onChange={(e) => setCity(e.target.value)}
        />
        <TextField
          label="City district"
          size="small"
          value={cityDistrict}
          onChange={(e) => setCityDistrict(e.target.value)}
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
        version={mapVersion?.version ?? ''}
        initialLatitude={isNaN(latitude) ? undefined : latitude}
        initialLongitude={isNaN(longitude) ? undefined : longitude}
        onPick={handlePick}
        onClose={() => setPickerOpen(false)}
      />
    </Modal>
  );
}
