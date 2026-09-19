import { Button, Stack, TextField } from '@mui/material';
import type { GeoObjectForm } from './geoObjectForm';
import './GeoObjectFormFields.scss';

/** Renders the fields as a fragment so they stay direct children of the
 * surrounding form `Stack` and pick up its spacing. */
export default function GeoObjectFormFields({
  form,
  onChange,
  onPickOnMap,
}: {
  form: GeoObjectForm;
  onChange: (key: keyof GeoObjectForm, value: string) => void;
  onPickOnMap: () => void;
}) {
  return (
    <>
      <TextField
        label="Name"
        size="small"
        required
        value={form.name}
        onChange={(e) => onChange('name', e.target.value)}
      />
      <TextField
        label="External ID"
        size="small"
        value={form.externalId}
        onChange={(e) => onChange('externalId', e.target.value)}
      />
      <Stack direction="row" spacing={2}>
        <TextField
          label="Latitude"
          size="small"
          type="number"
          required
          fullWidth
          slotProps={{ htmlInput: { step: 'any' } }}
          value={form.latitude}
          onChange={(e) => onChange('latitude', e.target.value)}
        />
        <TextField
          label="Longitude"
          size="small"
          type="number"
          required
          fullWidth
          slotProps={{ htmlInput: { step: 'any' } }}
          value={form.longitude}
          onChange={(e) => onChange('longitude', e.target.value)}
        />
      </Stack>
      <Button size="small" onClick={onPickOnMap} className="geo-object-form-fields__pick-on-map">
        Pick on map
      </Button>
      <TextField
        label="Street"
        size="small"
        value={form.street}
        onChange={(e) => onChange('street', e.target.value)}
      />
      <TextField
        label="House no."
        size="small"
        value={form.housenumber}
        onChange={(e) => onChange('housenumber', e.target.value)}
      />
      <TextField
        label="Postcode"
        size="small"
        value={form.postcode}
        onChange={(e) => onChange('postcode', e.target.value)}
      />
      <TextField
        label="City"
        size="small"
        value={form.city}
        onChange={(e) => onChange('city', e.target.value)}
      />
      <TextField
        label="City district"
        size="small"
        value={form.cityDistrict}
        onChange={(e) => onChange('cityDistrict', e.target.value)}
      />
    </>
  );
}
