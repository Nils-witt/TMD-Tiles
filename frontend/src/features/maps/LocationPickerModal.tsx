import { useEffect, useMemo, useState } from 'react';
import { Button, Stack, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { MapSummary } from '../../api/types';
import Modal from '../../components/Modal';
import MapCanvas from './MapCanvas';
import './LocationPickerModal.scss';

/** Full-screen map on which clicking or dragging drops a marker, with a
 * "Use this location" action. Stays a modal (rather than a page) so the form
 * it was opened from keeps its state. */
export default function LocationPickerModal({
  map,
  version,
  onClose,
  initialLatitude,
  initialLongitude,
  onPick,
}: {
  map: MapSummary | null | undefined;
  /** Tileset version to show; defaults to `map.currentVersion`. */
  version?: string;
  onClose: () => void;
  initialLatitude?: number;
  initialLongitude?: number;
  onPick: (latitude: number, longitude: number) => void;
}) {
  const { t } = useTranslation();
  const [position, setPosition] = useState<{ lat: number; lng: number } | null>(null);

  // Only re-sync when the modal opens, not on every keystroke in the form.
  useEffect(() => {
    if (!map) return;
    setPosition(
      initialLatitude != null && initialLongitude != null
        ? { lat: initialLatitude, lng: initialLongitude }
        : null,
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [map]);

  const handleConfirm = () => {
    if (position) onPick(position.lat, position.lng);
    onClose();
  };

  const provisionalFocus = useMemo(() => {
    return position
      ? { latitude: position.lat, longitude: position.lng }
      : initialLatitude != null && initialLongitude != null
        ? { latitude: initialLatitude, longitude: initialLongitude }
        : null;
  }, [position, initialLatitude, initialLongitude]);

  return (
    <Modal
      open={!!map}
      title={
        map
          ? t('locationPickerModal.title', { name: map.name })
          : t('locationPickerModal.titleDefault')
      }
      onClose={onClose}
      variant="full"
      noPadding
      headerExtra={
        <Stack direction="row" spacing={2} className="location-picker-modal__header-extra">
          <Typography variant="body2" color="text.secondary">
            {position
              ? t('locationPickerModal.coordinates', {
                  lat: position.lat.toFixed(6),
                  lng: position.lng.toFixed(6),
                })
              : t('locationPickerModal.clickToPlace')}
          </Typography>
          <Button size="small" variant="contained" disabled={!position} onClick={handleConfirm}>
            {t('locationPickerModal.useThisLocation')}
          </Button>
        </Stack>
      }
    >
      {map && (
        <MapCanvas
          mapUuid={map.uuid}
          version={version ?? map.currentVersion}
          initialLatitude={initialLatitude}
          initialLongitude={initialLongitude}
          focus={provisionalFocus}
          onClick={(lat, lng) => setPosition({ lat, lng })}
        />
      )}
    </Modal>
  );
}
