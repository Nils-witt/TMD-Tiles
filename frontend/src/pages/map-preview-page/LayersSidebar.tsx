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
import DrawIcon from '@mui/icons-material/Draw';
import EditIcon from '@mui/icons-material/Edit';
import VisibilityIcon from '@mui/icons-material/Visibility';
import VisibilityOffIcon from '@mui/icons-material/VisibilityOff';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import LayerColorInput from '../../features/maps/LayerColorInput.tsx';
import LayerDialog from '../../features/maps/LayerDialog.tsx';
import { layerNameFromFile } from '../../features/maps/layerName.ts';
import { useConfirm } from '../../hooks/useConfirm.ts';
import { useMap } from '../../hooks/useMap.ts';
import SyncedMapNotice from '../../features/maps/SyncedMapNotice.tsx';
import { isSyncedMap } from '../../features/maps/syncedMap.ts';
import './LayersSidebar.scss';

/** The GeoJSON layers of the selected version: each can be shown on the map,
 * and new ones are added from a GeoJSON file or drawn on the map. */
export default function LayersSidebar() {
  const {
    map,
    layers,
    visibleLayers,
    toggleLayerVisible,
    layerColors,
    setLayerColor,
    suggestLayerColor,
    saveLayer,
    editLayer,
    deleteLayer,
    layerDraft,
  } = useMap();
  const drafting = layerDraft.draft != null;
  // A synced map's layers come from its remote, so they can't be changed here.
  const readOnly = isSyncedMap(map);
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

  // Rejects, after showing the error, so the swatch goes back to the saved color.
  const onColor = async (name: string, color: string) => {
    setError(null);
    try {
      await setLayerColor(name, color);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      throw err;
    }
  };

  const onEdit = async (name: string) => {
    setError(null);
    try {
      await editLayer(name);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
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
          <div className="layers-sidebar__header-actions">
            <Button
              size="small"
              startIcon={<DrawIcon />}
              disabled={drafting || readOnly}
              onClick={() => layerDraft.start('point')}
            >
              Draw
            </Button>
            <Button
              size="small"
              variant="contained"
              startIcon={<AddIcon />}
              disabled={readOnly}
              onClick={() => fileInputRef.current?.click()}
            >
              Add layer
            </Button>
          </div>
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
        {map && <SyncedMapNotice map={map} />}
        <ErrorBanner message={error} />
        <List dense disablePadding className="layers-sidebar__list">
          {layers.map((l) => {
            const visible = visibleSet.has(l.name);
            return (
              <ListItem
                key={l.name}
                divider
                disablePadding
                secondaryAction={
                  <>
                    <LayerColorInput
                      className="layers-sidebar__color"
                      label={`Color of ${l.name}`}
                      color={layerColors[l.name]}
                      disabled={readOnly}
                      onSave={(color) => onColor(l.name, color)}
                    />
                    <IconButton
                      onClick={() => void onEdit(l.name)}
                      aria-label={`Edit ${l.name}`}
                      color="warning"
                      disabled={drafting || readOnly}
                    >
                      <EditIcon />
                    </IconButton>
                    <IconButton
                      onClick={() => void onDelete(l.name)}
                      aria-label={`Delete ${l.name}`}
                      color="error"
                      disabled={readOnly || layerDraft.draft?.editing?.name === l.name}
                    >
                      <DeleteIcon />
                    </IconButton>
                  </>
                }
              >
                <ListItemButton
                  className="layers-sidebar__item"
                  aria-pressed={visible}
                  onClick={() => toggleLayerVisible(l.name)}
                >
                  <ListItemIcon className="layers-sidebar__eye">
                    {visible ? (
                      <VisibilityIcon htmlColor={layerColors[l.name]} />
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
        colorFor={suggestLayerColor}
        onClose={() => setPicked(null)}
        onSubmit={(name, color) =>
          picked ? saveLayer(name, picked.text, color) : Promise.resolve()
        }
      />
    </>
  );
}
