import { type ChangeEvent, useMemo, useRef, useState } from 'react';
import {
  Button,
  IconButton,
  List,
  ListItem,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Paper,
  Typography,
} from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import DeleteIcon from '@mui/icons-material/Delete';
import VisibilityIcon from '@mui/icons-material/Visibility';
import VisibilityOffIcon from '@mui/icons-material/VisibilityOff';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import LayerDialog from '../../features/maps/LayerDialog.tsx';
import { layerColor } from '../../features/maps/layerColors.ts';
import { layerNameFromFile } from '../../features/maps/layerName.ts';
import { useConfirm } from '../../hooks/useConfirm.ts';
import { useMap } from '../../hooks/useMap.ts';
import './LayersSidebar.scss';

/** The GeoJSON layers of the selected version: each can be shown on the map,
 * and new ones are added from a GeoJSON file. */
export default function LayersSidebar() {
  const { layers, visibleLayers, toggleLayerVisible, saveLayer, deleteLayer } = useMap();
  const confirm = useConfirm();
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [error, setError] = useState<string | null>(null);
  // The file picked, waiting for the user to name (and confirm) the layer.
  const [picked, setPicked] = useState<{ name: string; text: string } | null>(null);

  const visibleSet = useMemo(() => new Set(visibleLayers), [visibleLayers]);
  const layerNames = useMemo(() => layers.map((l) => l.name), [layers]);

  const onFilePicked = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    // So picking the same file again fires a change.
    e.target.value = '';
    if (!file) return;
    setError(null);
    try {
      setPicked({ name: layerNameFromFile(file.name), text: await file.text() });
    } catch {
      setError('Could not read the file.');
    }
  };

  const onDelete = async (name: string) => {
    const ok = await confirm({
      title: 'Delete layer',
      message: `Delete the layer "${name}"? This cannot be undone.`,
      confirmLabel: 'Delete',
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await deleteLayer(name);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <Paper variant="outlined" className="layers-sidebar">
        <div className="layers-sidebar__header">
          <Typography variant="subtitle2">GeoJSON layers</Typography>
          <Button
            size="small"
            variant="contained"
            startIcon={<AddIcon />}
            onClick={() => fileInputRef.current?.click()}
          >
            Add layer
          </Button>
          <input
            ref={fileInputRef}
            type="file"
            accept=".geojson,.json,application/geo+json,application/json"
            className="layers-sidebar__file"
            aria-label="GeoJSON file"
            tabIndex={-1}
            onChange={(e) => void onFilePicked(e)}
          />
        </div>
        <ErrorBanner message={error} />
        <List dense disablePadding className="layers-sidebar__list">
          {layers.map((l, index) => {
            const visible = visibleSet.has(l.name);
            return (
              <ListItem
                key={l.name}
                divider
                disablePadding
                secondaryAction={
                  <IconButton
                    onClick={() => void onDelete(l.name)}
                    aria-label={`Delete ${l.name}`}
                    color="error"
                  >
                    <DeleteIcon />
                  </IconButton>
                }
              >
                <ListItemButton
                  className="layers-sidebar__item"
                  aria-pressed={visible}
                  onClick={() => toggleLayerVisible(l.name)}
                >
                  <ListItemIcon className="layers-sidebar__eye">
                    {visible ? (
                      <VisibilityIcon htmlColor={layerColor(index)} />
                    ) : (
                      <VisibilityOffIcon />
                    )}
                  </ListItemIcon>
                  <ListItemText
                    primary={l.name}
                    secondary={`Updated ${new Date(l.updatedAt).toLocaleString()} by ${l.updatedBy}`}
                  />
                </ListItemButton>
              </ListItem>
            );
          })}
          {layers.length === 0 && (
            <ListItem>
              <ListItemText
                secondary="No layers in this version yet"
                slotProps={{ secondary: { variant: 'body2' } }}
              />
            </ListItem>
          )}
        </List>
      </Paper>
      <LayerDialog
        open={picked != null}
        initialName={picked?.name ?? ''}
        existingNames={layerNames}
        onClose={() => setPicked(null)}
        onSubmit={(name) => (picked ? saveLayer(name, picked.text) : Promise.resolve())}
      />
    </>
  );
}
