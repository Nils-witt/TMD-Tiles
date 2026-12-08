import { useState } from 'react';
import { Button, IconButton, List, ListItem, ListItemText, Stack, Typography } from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import DeleteIcon from '@mui/icons-material/Delete';
import { useTranslation } from 'react-i18next';
import Modal from '../../components/Modal';
import ErrorBanner from '../../components/ErrorBanner';
import LayerColorInput from './LayerColorInput';
import GeoObjectGroupDialog from './GeoObjectGroupDialog';
import { useConfirm } from '../../hooks/useConfirm.ts';
import { useMap } from '../../hooks/useMap.ts';
import { isSyncedMap } from './syncedMap.ts';
import './GeoObjectGroupsDialog.scss';

/** Manages the geo object groups of the selected version: create, recolor
 * and delete. Deleting a group only ungroups its geo objects, it doesn't
 * delete them. Opened from the geo objects sidebar. */
export default function GeoObjectGroupsDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const {
    map,
    geoObjectGroups,
    geoObjectGroupColors,
    suggestGeoObjectGroupColor,
    saveGeoObjectGroup,
    setGeoObjectGroupColor,
    deleteGeoObjectGroup,
  } = useMap();
  const readOnly = isSyncedMap(map);
  const confirm = useConfirm();

  const [error, setError] = useState<string | null>(null);
  const [addOpen, setAddOpen] = useState(false);

  const groupNames = geoObjectGroups.map((g) => g.name);

  // Rejects, after showing the error, so the swatch goes back to the saved color.
  const onColor = async (name: string, color: string) => {
    setError(null);
    try {
      await setGeoObjectGroupColor(name, color);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      throw err;
    }
  };

  const onDelete = async (name: string) => {
    const ok = await confirm({
      title: t('geoObjectGroupsDialog.deleteTitle'),
      message: t('geoObjectGroupsDialog.deleteMessage', { name }),
      confirmLabel: t('common.delete'),
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await deleteGeoObjectGroup(name);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <Modal open={open} title={t('geoObjectGroupsDialog.title')} onClose={onClose}>
        <Stack spacing={2} className="geo-object-groups-dialog">
          <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
            <Typography variant="body2" color="text.secondary">
              {t('geoObjectGroupsDialog.description')}
            </Typography>
            <Button
              size="small"
              variant="contained"
              startIcon={<AddIcon />}
              disabled={readOnly}
              onClick={() => setAddOpen(true)}
            >
              {t('geoObjectGroupsDialog.addGroup')}
            </Button>
          </Stack>
          <ErrorBanner message={error} />
          <List dense disablePadding className="geo-object-groups-dialog__list">
            {geoObjectGroups.map((g) => (
              <ListItem
                key={g.name}
                divider
                secondaryAction={
                  <IconButton
                    onClick={() => void onDelete(g.name)}
                    aria-label={t('geoObjectGroupsDialog.deleteAria', { name: g.name })}
                    color="error"
                    disabled={readOnly}
                  >
                    <DeleteIcon />
                  </IconButton>
                }
              >
                <LayerColorInput
                  className="geo-object-groups-dialog__color"
                  label={t('geoObjectGroupsDialog.colorAria', { name: g.name })}
                  color={geoObjectGroupColors[g.name]!}
                  disabled={readOnly}
                  onSave={(color) => onColor(g.name, color)}
                />
                <ListItemText
                  primary={g.name}
                  secondary={t('geoObjectGroupsDialog.updatedBy', {
                    date: new Date(g.updatedAt).toLocaleString(),
                    name: g.updatedBy,
                  })}
                />
              </ListItem>
            ))}
            {geoObjectGroups.length === 0 && (
              <ListItem>
                <ListItemText
                  secondary={t('geoObjectGroupsDialog.empty')}
                  slotProps={{ secondary: { variant: 'body2' } }}
                />
              </ListItem>
            )}
          </List>
        </Stack>
      </Modal>
      <GeoObjectGroupDialog
        open={addOpen}
        existingNames={groupNames}
        colorFor={suggestGeoObjectGroupColor}
        onClose={() => setAddOpen(false)}
        onSubmit={saveGeoObjectGroup}
      />
    </>
  );
}
