import { useState } from 'react';
import { Button, CircularProgress, ListItemText, Menu, MenuItem } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { Address, NearbyAddress } from '../../api/types';
import { useApi } from '../../hooks/useApi';
import { useAddressServerAvailable } from '../../hooks/useAddressServer';
import { formatAddress } from '../../lib/address';

/** Looks up the addresses nearest to a position on the address server and
 * lets the user pick one, which is handed to `onSelect`. Renders nothing
 * without an address server; disabled until a position is entered. */
export default function AddressReverseButton({
  latitude,
  longitude,
  onSelect,
  onError,
}: {
  latitude: number | undefined;
  longitude: number | undefined;
  onSelect: (address: Address) => void;
  onError: (message: string) => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const available = useAddressServerAvailable();
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const [addresses, setAddresses] = useState<NearbyAddress[]>([]);
  const [loading, setLoading] = useState(false);

  if (!available) return null;

  const hasPosition =
    latitude !== undefined &&
    longitude !== undefined &&
    Math.abs(latitude) <= 90 &&
    Math.abs(longitude) <= 180;

  const handleClick = async (button: HTMLElement) => {
    if (!hasPosition) return;
    setLoading(true);
    try {
      setAddresses(await api.reverseGeocode(latitude, longitude));
      setAnchor(button);
    } catch (err) {
      onError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  };

  const handlePick = (address: NearbyAddress) => {
    setAnchor(null);
    onSelect(address);
  };

  return (
    <>
      <Button
        size="small"
        disabled={!hasPosition || loading}
        startIcon={loading ? <CircularProgress size={14} /> : undefined}
        onClick={(e) => void handleClick(e.currentTarget)}
      >
        {t('geoObjectDialog.reverseLookup')}
      </Button>
      <Menu anchorEl={anchor} open={anchor !== null} onClose={() => setAnchor(null)}>
        {addresses.length === 0 ? (
          <MenuItem disabled>{t('geoObjectDialog.reverseLookupNone')}</MenuItem>
        ) : (
          addresses.map((address) => (
            <MenuItem
              key={`${address.streetId}:${address.houseNumberId ?? ''}`}
              onClick={() => handlePick(address)}
            >
              <ListItemText
                primary={formatAddress(address)}
                secondary={t('geoObjectDialog.reverseLookupDistance', {
                  distance: Math.round(address.distanceMeters),
                })}
              />
            </MenuItem>
          ))
        )}
      </Menu>
    </>
  );
}
