import { useMemo, useState } from 'react';
import {
  Button,
  IconButton,
  List,
  ListItem,
  ListItemButton,
  ListItemText,
  Paper,
  TextField,
} from '@mui/material';
import type { GeoObject } from '../../../api/types';
import './GeoObjectsSidebar.scss';
import AddLocationAltIcon from '@mui/icons-material/AddLocationAlt';
import EditIcon from '@mui/icons-material/Edit';
import { useMap } from '../../../context/MapContext.tsx';
import GeoObjectDialog from '../GeoObjectDialog.tsx';

function addressLine(o: GeoObject): string {
  const street = [o.street, o.housenumber].filter(Boolean).join(' ');
  const city = [o.postcode, o.city].filter(Boolean).join(' ');
  return [street, city].filter(Boolean).join(', ');
}

export default function GeoObjectsSidebar() {
  const { geoObjects, selectedGeoObject, setSelectedGeoObject, saveGeoObject } = useMap();

  const [searchTerm, setSearchTerm] = useState('');
  const [editingObject, setEditingObject] = useState<Partial<GeoObject> | null>(null);

  const filteredObjects = useMemo(() => {
    return geoObjects.filter((o) => {
      return o.name.toLowerCase().includes(searchTerm.toLowerCase());
    });
  }, [geoObjects, searchTerm]);

  const onCreateObject = () => {
    setEditingObject({});
  };

  const onSubmitEditedObject = async (payload: Partial<GeoObject>) => {
    if (!editingObject) return;

    saveGeoObject(payload);
    setEditingObject(null);
  };

  return (
    <>
      <Paper variant="outlined" className="geo-objects-sidebar">
        <div className="geo-objects-sidebar__header">
          <TextField
            id="outlined-required"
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
                </>
              }
            >
              <ListItemButton
                selected={o.uuid === selectedGeoObject}
                onClick={() => setSelectedGeoObject(o.uuid)}
              >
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
      <GeoObjectDialog
        open={editingObject != null}
        onClose={() => setEditingObject(null)}
        geoObject={editingObject ?? {}}
        onSubmit={onSubmitEditedObject}
      />
    </>
  );
}
