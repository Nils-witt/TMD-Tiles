import { type FormEvent, useState } from 'react';
import { Autocomplete, Button, Stack, TextField } from '@mui/material';
import type { Address, GeoObject } from '../../api/types';
import { formatHouseNumber } from '../../lib/address';
import AddressReverseButton from './AddressReverseButton';
import AddressStreetField from './AddressStreetField';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import LocationPickerModal from './LocationPickerModal';
import './GeoObjectDialog.scss';
import { useMap } from '../../hooks/useMap.ts';

/** A coordinate typed into a number field: undefined while empty or not a finite number. */
function parseCoordinate(value: string): number | undefined {
  if (value.trim() === '') return undefined;
  const n = Number(value);
  return Number.isFinite(n) ? n : undefined;
}

/** Mounted by the modal only while it is open, so it starts from the geo
 * object it is opened with each time instead of syncing state from props. */
function GeoObjectForm({
  geoObject,
  onClose,
  onSubmit,
}: {
  geoObject: Partial<GeoObject>;
  onClose: () => void;
  onSubmit: (payload: Partial<GeoObject>) => Promise<void>;
}) {
  const { map, selectedVersion: mapVersion, geoObjectGroups } = useMap();
  const isEdit = !!geoObject.uuid;

  const [name, setName] = useState(geoObject.name ?? '');
  const [externalId, setExternalId] = useState(geoObject.externalId ?? '');
  const [latitude, setLatitude] = useState(
    geoObject.latitude !== undefined ? String(geoObject.latitude) : '',
  );
  const [longitude, setLongitude] = useState(
    geoObject.longitude !== undefined ? String(geoObject.longitude) : '',
  );
  const [street, setStreet] = useState(geoObject.street ?? '');
  const [housenumber, setHousenumber] = useState(geoObject.housenumber ?? '');
  const [postcode, setPostcode] = useState(geoObject.postcode ?? '');
  const [city, setCity] = useState(geoObject.city ?? '');
  const [cityDistrict, setCityDistrict] = useState(geoObject.cityDistrict ?? '');
  const [groups, setGroups] = useState<string[]>(geoObject.groups ?? []);

  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [pickerOpen, setPickerOpen] = useState(false);

  const handlePick = (pickedLatitude: number, pickedLongitude: number) => {
    setLatitude(String(pickedLatitude));
    setLongitude(String(pickedLongitude));
    setPickerOpen(false);
  };

  const fillAddress = (address: Address) => {
    setStreet(address.street);
    setHousenumber(formatHouseNumber(address));
    setPostcode(address.postcode ?? '');
    setCity(address.city);
    setCityDistrict(address.district);
  };

  const handleAddressSelect = (address: Address) => {
    fillAddress(address);
    // Fill in a position, but never silently move one that was entered.
    if (latitude.trim() === '' && longitude.trim() === '') {
      setLatitude(String(address.latitude));
      setLongitude(String(address.longitude));
    }
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    const lat = parseCoordinate(latitude);
    const lng = parseCoordinate(longitude);
    if (lat === undefined || lat < -90 || lat > 90) {
      setError('Latitude must be a number between -90 and 90.');
      return;
    }
    if (lng === undefined || lng < -180 || lng > 180) {
      setError('Longitude must be a number between -180 and 180.');
      return;
    }
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit({
        uuid: geoObject.uuid,
        name,
        externalId,
        latitude: lat,
        longitude: lng,
        street,
        housenumber,
        postcode,
        city,
        cityDistrict,
        groups,
      });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setSubmitting(false);
    }
  };

  return (
    <>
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
            onChange={(e) => setLatitude(e.target.value)}
          />
          <TextField
            label="Longitude"
            size="small"
            type="number"
            required
            fullWidth
            slotProps={{ htmlInput: { step: 'any' } }}
            value={longitude}
            onChange={(e) => setLongitude(e.target.value)}
          />
        </Stack>
        <Stack direction="row" spacing={1} className="geo-object-dialog__position-actions">
          <Button
            size="small"
            onClick={() => setPickerOpen(true)}
            className="geo-object-form-fields__pick-on-map"
          >
            Pick on map
          </Button>
          {/* Fills the address only: the position it was looked up from stays. */}
          <AddressReverseButton
            latitude={parseCoordinate(latitude)}
            longitude={parseCoordinate(longitude)}
            onSelect={fillAddress}
            onError={setError}
          />
        </Stack>
        <AddressStreetField
          label="Street"
          value={street}
          onChange={setStreet}
          onSelect={handleAddressSelect}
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
        <Autocomplete
          multiple
          size="small"
          options={geoObjectGroups.map((g) => g.name)}
          value={groups}
          onChange={(_, value) => setGroups(value)}
          renderInput={(params) => (
            <TextField
              {...params}
              label="Groups"
              placeholder={geoObjectGroups.length === 0 ? 'No groups yet' : 'Add group'}
            />
          )}
        />
        <Stack direction="row" spacing={1} className="geo-object-dialog__actions">
          <Button onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button type="submit" variant="contained" disabled={submitting}>
            {isEdit ? 'Save' : 'Add'}
          </Button>
        </Stack>
      </Stack>
      <LocationPickerModal
        map={pickerOpen ? map : null}
        version={mapVersion?.version ?? ''}
        initialLatitude={parseCoordinate(latitude)}
        initialLongitude={parseCoordinate(longitude)}
        onPick={handlePick}
        onClose={() => setPickerOpen(false)}
      />
    </>
  );
}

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
  return (
    <Modal
      open={open}
      title={geoObject.uuid ? 'Edit geo object' : 'Add geo object'}
      onClose={onClose}
    >
      <GeoObjectForm geoObject={geoObject} onClose={onClose} onSubmit={onSubmit} />
    </Modal>
  );
}
