import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Checkbox,
  Divider,
  IconButton,
  List,
  ListItem,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Menu,
  MenuItem,
  Paper,
  TextField,
  Tooltip,
} from '@mui/material';
import type { GeoObject } from '../../api/types';
import './GeoObjectsSidebar.scss';
import AddLocationAltIcon from '@mui/icons-material/AddLocationAlt';
import EditIcon from '@mui/icons-material/Edit';
import DeleteIcon from '@mui/icons-material/Delete';
import EditRoadIcon from '@mui/icons-material/EditRoad';
import MoreVertIcon from '@mui/icons-material/MoreVert';
import SortIcon from '@mui/icons-material/Sort';
import WorkspacesIcon from '@mui/icons-material/Workspaces';
import { useMap } from '../../hooks/useMap.ts';
import GeoObjectDialog from '../../features/maps/GeoObjectDialog.tsx';
import GeoObjectGroupsDialog from '../../features/maps/GeoObjectGroupsDialog.tsx';
import GeoObjectsAddressDialog from '../../features/maps/GeoObjectsAddressDialog.tsx';
import GeoObjectsImportDialog from '../../features/maps/GeoObjectsImportDialog.tsx';
import { geoObjectsToCsv } from '../../features/maps/geoObjectsCsv.ts';
import {
  GEO_OBJECT_SORT_OPTIONS,
  sortGeoObjects,
  type GeoObjectSortKey,
} from '../../features/maps/geoObjectSort.ts';
import type { SortDirection } from '../../lib/sort.ts';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import { useConfirm } from '../../hooks/useConfirm.ts';
import SyncedMapNotice from '../../features/maps/SyncedMapNotice.tsx';
import { isSyncedMap } from '../../features/maps/syncedMap.ts';

function addressLine(o: GeoObject): string {
  const street = [o.street, o.housenumber].filter(Boolean).join(' ');
  const city = [o.postcode, o.city].filter(Boolean).join(' ');
  return [street, city].filter(Boolean).join(', ');
}

export default function GeoObjectsSidebar() {
  const {
    geoObjects,
    geoObjectFilter,
    setGeoObjectFilter,
    filteredGeoObjects,
    showGeoObjectsOnMap,
    setShowGeoObjectsOnMap,
    selectedGeoObjects,
    setSelectedGeoObjects,
    toggleSelectedGeoObject,
    saveGeoObject,
    deleteGeoObjects,
    patchGeoObjects,
    importGeoObjects,
    addGeoObjectsToGroup,
    geoObjectGroups,
    map,
    selectedVersion,
  } = useMap();
  const confirm = useConfirm();
  // A synced map's geo objects come from its remote, so they can't be changed here.
  const readOnly = isSyncedMap(map);

  const [actionError, setActionError] = useState<string | null>(null);
  const [editingObject, setEditingObject] = useState<Partial<GeoObject> | null>(null);
  const [addressDialogOpen, setAddressDialogOpen] = useState(false);
  const [importDialogOpen, setImportDialogOpen] = useState(false);
  const [groupsDialogOpen, setGroupsDialogOpen] = useState(false);
  const [menuAnchor, setMenuAnchor] = useState<HTMLElement | null>(null);
  const [addToGroupAnchor, setAddToGroupAnchor] = useState<HTMLElement | null>(null);
  const [sortAnchor, setSortAnchor] = useState<HTMLElement | null>(null);
  const [sortKey, setSortKey] = useState<GeoObjectSortKey>('name');
  const [sortDirection, setSortDirection] = useState<SortDirection>('asc');

  const sortedGeoObjects = useMemo(
    () => sortGeoObjects(filteredGeoObjects, sortKey, sortDirection),
    [filteredGeoObjects, sortKey, sortDirection],
  );

  // A marker click selects an object that may be scrolled out of the list.
  const selectedSet = useMemo(() => new Set(selectedGeoObjects), [selectedGeoObjects]);
  const focusedId = selectedGeoObjects[selectedGeoObjects.length - 1];
  const focusedItemRef = useRef<HTMLDivElement | null>(null);
  useEffect(() => {
    focusedItemRef.current?.scrollIntoView?.({ block: 'nearest' });
  }, [focusedId]);

  // Checked ids of objects that still exist, so a reload or version switch
  // never leaves stale ids behind. Filtering keeps the check: it's hidden, not dropped.
  const checkedObjects = useMemo(
    () => geoObjects.filter((o) => selectedSet.has(o.uuid)),
    [geoObjects, selectedSet],
  );
  const checkedVisible = filteredGeoObjects.filter((o) => selectedSet.has(o.uuid)).length;
  const allVisibleChecked =
    filteredGeoObjects.length > 0 && checkedVisible === filteredGeoObjects.length;

  const toggleAllVisible = () => {
    if (allVisibleChecked) {
      setSelectedGeoObjects([]);
    } else {
      setSelectedGeoObjects(filteredGeoObjects.map((o) => o.uuid));
    }
  };

  // The ticked objects, or everything in this version when none are ticked.
  const exportObjects = checkedObjects.length > 0 ? checkedObjects : geoObjects;

  const onExportCsv = () => {
    setMenuAnchor(null);
    const blob = new Blob([geoObjectsToCsv(exportObjects)], { type: 'text/csv;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    const base = (map?.name ?? 'map').replace(/[^\w.-]+/g, '_');
    a.download = `${base}-v${selectedVersion?.version ?? ''}-geo-objects.csv`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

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
    setActionError(null);
    try {
      await deleteGeoObjects(objects.map((o) => o.uuid));
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
    }
  };

  const onAddToGroup = async (groupName: string) => {
    setAddToGroupAnchor(null);
    setActionError(null);
    try {
      await addGeoObjectsToGroup(
        checkedObjects.map((o) => o.uuid),
        groupName,
      );
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <>
      <Paper variant="outlined" className="geo-objects-sidebar">
        <div className="geo-objects-sidebar__header">
          <TextField
            label="Search"
            value={geoObjectFilter}
            onChange={(e) => setGeoObjectFilter(e.target.value)}
            size={'small'}
          />
          <div className="geo-objects-sidebar__header-actions">
            <Tooltip title={"Create new geo object"}>
              <IconButton
                size="small"
                aria-label="Create new geo object"
                disabled={readOnly}
                onClick={onCreateObject}
                color={"primary"}
              >
                <AddLocationAltIcon />
              </IconButton>
            </Tooltip>
            <Tooltip title="Sort">
              <IconButton
                size="small"
                aria-label="Sort geo objects"
                aria-haspopup="menu"
                onClick={(e) => setSortAnchor(e.currentTarget)}
                color={"primary"}
              >
                <SortIcon />
              </IconButton>
            </Tooltip>
            <Tooltip title={"More actions"}>
            <IconButton
              size="small"
              aria-label="More actions"
              aria-haspopup="menu"
              onClick={(e) => setMenuAnchor(e.currentTarget)}
              color={"primary"}
            >
              <MoreVertIcon />
            </IconButton>
            </Tooltip>
          </div>
          <Menu anchorEl={sortAnchor} open={sortAnchor != null} onClose={() => setSortAnchor(null)}>
            {GEO_OBJECT_SORT_OPTIONS.map(({ key, label }) => (
              <MenuItem
                key={key}
                selected={sortKey === key}
                onClick={() => {
                  setSortKey(key);
                  setSortAnchor(null);
                }}
              >
                {label}
              </MenuItem>
            ))}
            <Divider />
            <MenuItem
              selected={sortDirection === 'asc'}
              onClick={() => {
                setSortDirection('asc');
                setSortAnchor(null);
              }}
            >
              Ascending
            </MenuItem>
            <MenuItem
              selected={sortDirection === 'desc'}
              onClick={() => {
                setSortDirection('desc');
                setSortAnchor(null);
              }}
            >
              Descending
            </MenuItem>
          </Menu>
          <Menu anchorEl={menuAnchor} open={menuAnchor != null} onClose={() => setMenuAnchor(null)}>
            <MenuItem
              disabled={readOnly}
              onClick={() => {
                setMenuAnchor(null);
                setImportDialogOpen(true);
              }}
            >
              Import CSV…
            </MenuItem>
            <MenuItem onClick={onExportCsv} disabled={exportObjects.length === 0}>
              {checkedObjects.length > 0
                ? `Export ${checkedObjects.length} selected as CSV`
                : `Export all (${geoObjects.length}) as CSV`}
            </MenuItem>
            <Divider />
            <MenuItem
              onClick={() => {
                setMenuAnchor(null);
                setGroupsDialogOpen(true);
              }}
            >
              Manage groups…
            </MenuItem>
            <MenuItem
                onClick={() => setShowGeoObjectsOnMap(!showGeoObjectsOnMap)}
                >
              {showGeoObjectsOnMap ? 'Hide geo objects on map' : 'Show all geo objects on map'}
            </MenuItem>
          </Menu>
        </div>
        <div className="geo-objects-sidebar__selection">
          <Checkbox
            size="small"
            edge="start"
            checked={allVisibleChecked}
            indeterminate={checkedVisible > 0 && !allVisibleChecked}
            disabled={filteredGeoObjects.length === 0}
            onChange={toggleAllVisible}
            slotProps={{ input: { 'aria-label': 'Select all shown geo objects' } }}
          />
          <span className="geo-objects-sidebar__selection-label">
            {checkedObjects.length > 0 ? `${checkedObjects.length} selected` : 'Select all'}
          </span>
          {checkedObjects.length > 0 && (
            <>
              <Tooltip title={"Edit selected objects' address"}>
                <IconButton
                    size={"small"}
                    disabled={readOnly}
                    aria-haspopup="menu"
                    color="warning"
                    onClick={() => setAddressDialogOpen(true)}>
                  <EditRoadIcon />
                </IconButton>
              </Tooltip>
              <Tooltip title={"Add to group"}>
                <IconButton
                    size={"small"}
                    disabled={readOnly || geoObjectGroups.length === 0}
                    aria-haspopup="menu"
                    color={"primary"}
                    onClick={(e) => setAddToGroupAnchor(e.currentTarget)}>
                  <WorkspacesIcon />
                </IconButton>
              </Tooltip>
              <Menu
                anchorEl={addToGroupAnchor}
                open={addToGroupAnchor != null}
                onClose={() => setAddToGroupAnchor(null)}
              >
                {geoObjectGroups.map((g) => (
                  <MenuItem key={g.name} onClick={() => void onAddToGroup(g.name)}>
                    {g.name}
                  </MenuItem>
                ))}
              </Menu>
              <Tooltip title={"Delete selected objects"}>
                <IconButton
                    size={"small"}
                    disabled={readOnly}
                    aria-haspopup="menu"
                    color="error"
                    onClick={() => void onDeleteObjects(checkedObjects)}>
                  <DeleteIcon />
                </IconButton>
              </Tooltip>
            </>
          )}
        </div>
        {map && <SyncedMapNotice map={map} />}
        <ErrorBanner message={actionError} />
        <List dense disablePadding className="geo-objects-sidebar__list">
          {sortedGeoObjects.map((o) => (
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
                    disabled={readOnly}
                  >
                    <EditIcon />
                  </IconButton>
                  <IconButton
                    onClick={() => void onDeleteObjects([o])}
                    aria-label="Delete"
                    color={'error'}
                    disabled={readOnly}
                  >
                    <DeleteIcon />
                  </IconButton>
                </>
              }
            >
              <ListItemButton
                className="geo-objects-sidebar__item"
                selected={selectedSet.has(o.uuid)}
                ref={o.uuid === focusedId ? focusedItemRef : undefined}
                onClick={(e) => {
                  // Ctrl/Cmd-click builds up a multi-selection, a plain click replaces it.
                  if (e.ctrlKey || e.metaKey) toggleSelectedGeoObject(o.uuid);
                  else setSelectedGeoObjects([o.uuid]);
                }}
              >
                <ListItemIcon className="geo-objects-sidebar__check">
                  <Checkbox
                    size="small"
                    edge="start"
                    checked={selectedSet.has(o.uuid)}
                    tabIndex={-1}
                    disableRipple
                    onClick={(e) => e.stopPropagation()}
                    onChange={() => toggleSelectedGeoObject(o.uuid)}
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
          {filteredGeoObjects.length === 0 && (
            <ListItem>
              <ListItemText
                secondary="No geo objects for this version or filter"
                slotProps={{ secondary: { variant: 'body2' } }}
              />
            </ListItem>
          )}
        </List>
      </Paper>
      <GeoObjectsImportDialog
        open={importDialogOpen}
        onClose={() => setImportDialogOpen(false)}
        onSubmit={importGeoObjects}
      />
      <GeoObjectGroupsDialog open={groupsDialogOpen} onClose={() => setGroupsDialogOpen(false)} />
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
