import { useMemo, useState } from 'react';
import {
  Button,
  Checkbox,
  IconButton,
  List,
  ListItem,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Paper,
  TextField,
} from '@mui/material';
import type { GeoObject } from '../../../api/types';
import './GeoObjectsSidebar.scss';
import AddLocationAltIcon from '@mui/icons-material/AddLocationAlt';
import EditIcon from '@mui/icons-material/Edit';
import DeleteIcon from '@mui/icons-material/Delete';
import { useMap } from '../useMap.ts';
import GeoObjectDialog from '../GeoObjectDialog.tsx';
import GeoObjectsAddressDialog from '../GeoObjectsAddressDialog.tsx';
import ErrorBanner from '../../../components/ErrorBanner.tsx';
import { useConfirm } from '../../../components/confirm/useConfirm.ts';

function addressLine(o: GeoObject): string {
  const street = [o.street, o.housenumber].filter(Boolean).join(' ');
  const city = [o.postcode, o.city].filter(Boolean).join(' ');
  return [street, city].filter(Boolean).join(', ');
}

export default function GeoObjectsSidebar() {
  const {
    geoObjects,
    selectedGeoObject,
    setSelectedGeoObject,
    saveGeoObject,
    deleteGeoObjects,
    patchGeoObjects,
  } = useMap();
  const confirm = useConfirm();

  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [searchTerm, setSearchTerm] = useState('');
  const [checked, setChecked] = useState<ReadonlySet<string>>(new Set());
  const [editingObject, setEditingObject] = useState<Partial<GeoObject> | null>(null);
  const [addressDialogOpen, setAddressDialogOpen] = useState(false);

  const filteredObjects = useMemo(() => {
    return geoObjects.filter((o) => {
      return o.name.toLowerCase().includes(searchTerm.toLowerCase());
    });
  }, [geoObjects, searchTerm]);

  // Checked ids of objects that still exist, so a reload or version switch
  // never leaves stale ids behind. Filtering keeps the check: it's hidden, not dropped.
  const checkedObjects = useMemo(
    () => geoObjects.filter((o) => checked.has(o.uuid)),
    [geoObjects, checked],
  );
  const checkedVisible = filteredObjects.filter((o) => checked.has(o.uuid)).length;
  const allVisibleChecked = filteredObjects.length > 0 && checkedVisible === filteredObjects.length;

  const toggleChecked = (uuid: string) =>
    setChecked((prev) => {
      const next = new Set(prev);
      if (!next.delete(uuid)) next.add(uuid);
      return next;
    });

  const toggleAllVisible = () =>
    setChecked((prev) => {
      const next = new Set(prev);
      for (const o of filteredObjects) {
        if (allVisibleChecked) next.delete(o.uuid);
        else next.add(o.uuid);
      }
      return next;
    });

  const onCreateObject = () => {
    setEditingObject({});
  };

  const onDeleteObjects = async (objects: GeoObject[]) => {
    if (objects.length === 0) return;
    const ok = await confirm({
      title: objects.length === 1 ? 'Delete geo object' : 'Delete geo objects',
      message:
        objects.length === 1
          ? `Delete "${objects[0].name}"? This cannot be undone.`
          : `Delete ${objects.length} geo objects? This cannot be undone.`,
      confirmLabel: 'Delete',
      destructive: true,
    });
    if (!ok) return;
    setDeleteError(null);
    try {
      await deleteGeoObjects(objects.map((o) => o.uuid));
    } catch (err) {
      setDeleteError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <Paper variant="outlined" className="geo-objects-sidebar">
        <div className="geo-objects-sidebar__header">
          <TextField
            label="Search"
            value={searchTerm}
            onChange={(e) => setSearchTerm(e.target.value)}
            size={'small'}
          />
          <Button
            size="small"
            variant="contained"
            startIcon={<AddLocationAltIcon />}
            onClick={onCreateObject}
          >
            New
          </Button>
        </div>
        <div className="geo-objects-sidebar__selection">
          <Checkbox
            size="small"
            edge="start"
            checked={allVisibleChecked}
            indeterminate={checkedVisible > 0 && !allVisibleChecked}
            disabled={filteredObjects.length === 0}
            onChange={toggleAllVisible}
            slotProps={{ input: { 'aria-label': 'Select all shown geo objects' } }}
          />
          <span className="geo-objects-sidebar__selection-label">
            {checkedObjects.length > 0 ? `${checkedObjects.length} selected` : 'Select all'}
          </span>
          {checkedObjects.length > 0 && (
            <>
              <Button size="small" onClick={() => setChecked(new Set())}>
                Clear
              </Button>
              <Button
                size="small"
                color="warning"
                startIcon={<EditIcon />}
                onClick={() => setAddressDialogOpen(true)}
              >
                Address
              </Button>
              <Button
                size="small"
                color="error"
                startIcon={<DeleteIcon />}
                onClick={() => void onDeleteObjects(checkedObjects)}
              >
                Delete
              </Button>
            </>
          )}
        </div>
        <ErrorBanner message={deleteError} />
        <List dense disablePadding className="geo-objects-sidebar__list">
          {filteredObjects.map((o) => (
            <ListItem
              key={o.uuid}
              divider
              disablePadding
              secondaryAction={
                <>
                  <IconButton
                    onClick={() => setEditingObject(o)}
                    aria-label="Edit"
                    color={'warning'}
                  >
                    <EditIcon />
                  </IconButton>
                  <IconButton
                    onClick={() => void onDeleteObjects([o])}
                    aria-label="Delete"
                    color={'error'}
                  >
                    <DeleteIcon />
                  </IconButton>
                </>
              }
            >
              <ListItemButton
                className="geo-objects-sidebar__item"
                selected={o.uuid === selectedGeoObject}
                onClick={() => setSelectedGeoObject(o.uuid)}
              >
                <ListItemIcon className="geo-objects-sidebar__check">
                  <Checkbox
                    size="small"
                    edge="start"
                    checked={checked.has(o.uuid)}
                    tabIndex={-1}
                    disableRipple
                    onClick={(e) => e.stopPropagation()}
                    onChange={() => toggleChecked(o.uuid)}
                    slotProps={{ input: { 'aria-label': `Select ${o.name}` } }}
                  />
                </ListItemIcon>
                <ListItemText
                  primary={o.name}
                  secondary={
                    <>
                      {addressLine(o) && (
                        <>
                          {addressLine(o)}
                          <br />
                        </>
                      )}
                      {o.latitude.toFixed(6)}, {o.longitude.toFixed(6)}
                    </>
                  }
                />
              </ListItemButton>
            </ListItem>
          ))}
          {filteredObjects.length === 0 && (
            <ListItem>
              <ListItemText
                secondary="No geo objects for this version or filter"
                slotProps={{ secondary: { variant: 'body2' } }}
              />
            </ListItem>
          )}
        </List>
      </Paper>
      <GeoObjectsAddressDialog
        open={addressDialogOpen}
        count={checkedObjects.length}
        onClose={() => setAddressDialogOpen(false)}
        onSubmit={(patch) =>
          patchGeoObjects(
            checkedObjects.map((o) => o.uuid),
            patch,
          )
        }
      />
      <GeoObjectDialog
        open={editingObject != null}
        onClose={() => setEditingObject(null)}
        geoObject={editingObject ?? {}}
        onSubmit={saveGeoObject}
      />
    </>
  );
}
