import { useState } from 'react';
import { Button, IconButton, List, ListItem, ListItemText, Stack, Typography } from '@mui/material';
import Modal from '../../components/Modal';
import ErrorBanner from '../../components/ErrorBanner';
import LayerColorInput from './LayerColorInput';
import GeoObjectGroupDialog from './GeoObjectGroupDialog';
import { useConfirm } from '../../hooks/useConfirm.ts';
import { useMap } from '../../hooks/useMap.ts';
import { mapAccess } from './mapAccess.ts';
import './GeoObjectGroupsDialog.scss';
import SymbolIcon from '@/components/symbols/SymbolIcon';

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
  const {
    map,
    geoObjectGroups,
    geoObjectGroupColors,
    suggestGeoObjectGroupColor,
    saveGeoObjectGroup,
    setGeoObjectGroupColor,
    deleteGeoObjectGroup,
  } = useMap();
  const { canEditGeoObjects, canDeleteGeoObjects } = mapAccess(map);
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
      title: 'Delete geo object group',
      message: `Delete the group "${name}"? Its geo objects will be ungrouped, not deleted.`,
      confirmLabel: 'Delete',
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
      <Modal open={open} title="Geo object groups" onClose={onClose}>
        <Stack spacing={2} className="geo-object-groups-dialog">
          <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
            <Typography variant="body2" color="text.secondary">
              Groups a geo object can belong to, for organizing and color-coding them.
            </Typography>
            <Button
              size="small"
              variant="contained"
              startIcon={<SymbolIcon name="add" />}
              disabled={!canEditGeoObjects}
              onClick={() => setAddOpen(true)}
            >
              Add group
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
                    aria-label={`Delete ${g.name}`}
                    color="error"
                    disabled={!canDeleteGeoObjects}
                  >
                    <SymbolIcon name="delete" />
                  </IconButton>
                }
              >
                <LayerColorInput
                  className="geo-object-groups-dialog__color"
                  label={`Color of ${g.name}`}
                  color={geoObjectGroupColors[g.name]!}
                  disabled={!canEditGeoObjects}
                  onSave={(color) => onColor(g.name, color)}
                />
                <ListItemText
                  primary={g.name}
                  secondary={`Updated ${new Date(g.updatedAt).toLocaleString()} by ${g.updatedBy}`}
                />
              </ListItem>
            ))}
            {geoObjectGroups.length === 0 && (
              <ListItem>
                <ListItemText
                  secondary="No geo object groups in this version yet"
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
