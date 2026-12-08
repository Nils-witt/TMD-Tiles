import { useState } from 'react';
import { Autocomplete, TextField } from '@mui/material';
import type { Address } from '../../api/types';
import {
  MIN_ADDRESS_SEARCH,
  useAddressSearch,
  useAddressServerAvailable,
} from '../../hooks/useAddressServer';
import { formatAddress } from '../../lib/address';

/** The street field of a geo object address. With an address server
 * configured it suggests addresses as you type; picking one hands the whole
 * address to `onSelect`. Free text is always accepted. */
export default function AddressStreetField({
  label,
  value,
  onChange,
  onSelect,
}: {
  label: string;
  value: string;
  onChange: (street: string) => void;
  onSelect: (address: Address) => void;
}) {
  const available = useAddressServerAvailable();
  // Searching stops once a suggestion is picked, until the street is typed in again.
  const [typing, setTyping] = useState(false);
  const { addresses, loading } = useAddressSearch(value, available && typing);

  if (!available) {
    return (
      <TextField
        label={label}
        size="small"
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    );
  }

  return (
    <Autocomplete<Address, false, false, true>
      freeSolo
      size="small"
      options={addresses}
      value={null}
      inputValue={value}
      onInputChange={(_, text, reason) => {
        // 'reset' fires with the picked option's label, which onSelect handles.
        if (reason !== 'input' && reason !== 'clear') return;
        setTyping(true);
        onChange(text);
      }}
      onChange={(_, picked) => {
        if (picked && typeof picked !== 'string') {
          setTyping(false);
          onSelect(picked);
        }
      }}
      getOptionLabel={(option) => (typeof option === 'string' ? option : option.street)}
      getOptionKey={(option) =>
        typeof option === 'string' ? option : `${option.streetId}:${option.houseNumberId ?? ''}`
      }
      renderOption={({ key, ...props }, option) => (
        <li key={key} {...props}>
          {formatAddress(option)}
        </li>
      )}
      // The server already filtered.
      filterOptions={(options) => options}
      loading={loading}
      noOptionsText={
        value.trim().length < MIN_ADDRESS_SEARCH
          ? 'Type at least 2 letters to search addresses.'
          : 'No matching address. You can keep the typed street.'
      }
      renderInput={(params) => (
        <TextField
          {...params}
          label={label}
          helperText="Pick a suggestion to fill in the whole address."
        />
      )}
    />
  );
}
