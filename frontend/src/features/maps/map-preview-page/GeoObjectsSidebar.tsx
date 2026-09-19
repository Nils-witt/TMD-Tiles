import { type ReactNode, useMemo, useState } from 'react';
import {
  Button,
  IconButton,
  List,
  ListItem,
  ListItemButton,
  ListItemText,
  Paper,
  TextField,
  Typography,
} from '@mui/material';
import type { GeoObject } from '../../../api/types';
import './GeoObjectsSidebar.scss';
import AddLocationAltIcon from '@mui/icons-material/AddLocationAlt';
import EditLocationIcon from '@mui/icons-material/EditLocation';

function addressLine(o: GeoObject): string {
  const street = [o.street, o.housenumber].filter(Boolean).join(' ');
  const city = [o.postcode, o.city].filter(Boolean).join(' ');
  return [street, city].filter(Boolean).join(', ');
}

export default function GeoObjectsSidebar({
  objects,
  selectedUuid,
  onSelect,
  disabled,
  onMoveObject,
  onCreateObject,
}: {
  objects: GeoObject[];
  selectedUuid: string | null;
  onSelect: (o: GeoObject) => void;
  /** Blocks switching to another entry, e.g. while a position is being edited. */
  disabled?: boolean;
  /** Rendered between the title and the list. */
  actions?: ReactNode;
  onMoveObject: (uuid: string) => void;
  onCreateObject: () => void;
}) {
  const [searchTerm, setSearchTerm] = useState('');

  const filteredObjects = useMemo(() => {
    return objects.filter((o) => {
      return o.name.toLowerCase().includes(searchTerm.toLowerCase());
    });
  }, [objects, searchTerm]);

  return (
    <Paper variant="outlined" className="geo-objects-sidebar">
      <div className="geo-objects-sidebar__header">
        <Typography variant="subtitle1" component="h2">
          Geo objects
        </Typography>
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
          disabled={disabled}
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
              <IconButton
                onClick={() => onMoveObject(o.uuid)}
                disabled={disabled}
                aria-label="Move"
                color={'warning'}
              >
                <EditLocationIcon />
              </IconButton>
            }
          >
            <ListItemButton
              selected={o.uuid === selectedUuid}
              disabled={disabled}
              onClick={() => onSelect(o)}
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
        {objects.length === 0 && (
          <ListItem>
            <ListItemText
              secondary="No geo objects for this version."
              slotProps={{ secondary: { variant: 'body2' } }}
            />
          </ListItem>
        )}
      </List>
    </Paper>
  );
}
