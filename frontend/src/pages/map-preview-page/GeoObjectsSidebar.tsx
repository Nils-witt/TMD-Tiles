import { type MouseEvent, useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Badge,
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
import { useMap } from '../../hooks/useMap.ts';
import GeoObjectDialog from '../../features/maps/GeoObjectDialog.tsx';
import GeoObjectGroupsDialog from '../../features/maps/GeoObjectGroupsDialog.tsx';
import GeoObjectsAddressDialog from '../../features/maps/GeoObjectsAddressDialog.tsx';
import GeoObjectsImportDialog from '../../features/maps/GeoObjectsImportDialog.tsx';
import { geoObjectsToCsv } from '../../features/maps/geoObjectsCsv.ts';
import {
  GEO_OBJECT_SORT_OPTIONS,
  isGeoObjectGroupFilterActive,
  NO_GEO_OBJECT_GROUP_FILTER,
  sortGeoObjects,
  type GeoObjectSortKey,
} from '../../features/maps/geoObjectSort.ts';
import {
  GEO_OBJECT_DISPLAY_FIELD_OPTIONS,
  geoObjectDisplayLines,
  loadGeoObjectDisplayFields,
  saveGeoObjectDisplayFields,
  type GeoObjectDisplayField,
} from '../../features/maps/geoObjectDisplayFields.ts';
import type { SortDirection } from '../../lib/sort.ts';
import ErrorBanner from '../../components/ErrorBanner.tsx';
import { useConfirm } from '../../hooks/useConfirm.ts';
import { useAddressServerAvailable } from '../../hooks/useAddressServer.ts';
import SyncedMapNotice from '../../features/maps/SyncedMapNotice.tsx';
import { mapAccess } from '../../features/maps/mapAccess.ts';
import SymbolIcon from '@/components/symbols/SymbolIcon';

export default function GeoObjectsSidebar() {
  const {
    geoObjects,
    geoObjectFilter,
    setGeoObjectFilter,
    geoObjectGroupFilter,
    setGeoObjectGroupFilter,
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
    lookUpGeoObjectAddresses,
    geoObjectGroups,
    map,
    selectedVersion,
  } = useMap();
  const confirm = useConfirm();
  const addressServerAvailable = useAddressServerAvailable();
  // Off without the rights, and for a synced map, whose geo objects come from its remote.
  const { canEditGeoObjects, canDeleteGeoObjects } = mapAccess(map);

  const [actionError, setActionError] = useState<string | null>(null);
  const [actionNotice, setActionNotice] = useState<string | null>(null);
  const [lookingUpAddresses, setLookingUpAddresses] = useState(false);
  const [editingObject, setEditingObject] = useState<Partial<GeoObject> | null>(null);
  const [addressDialogOpen, setAddressDialogOpen] = useState(false);
  const [importDialogOpen, setImportDialogOpen] = useState(false);
  const [groupsDialogOpen, setGroupsDialogOpen] = useState(false);
  const [menuAnchor, setMenuAnchor] = useState<HTMLElement | null>(null);
  const [addToGroupAnchor, setAddToGroupAnchor] = useState<HTMLElement | null>(null);
  const [sortAnchor, setSortAnchor] = useState<HTMLElement | null>(null);
  const [filterAnchor, setFilterAnchor] = useState<HTMLElement | null>(null);
  const [displayAnchor, setDisplayAnchor] = useState<HTMLElement | null>(null);
  const [sortKey, setSortKey] = useState<GeoObjectSortKey>('name');
  const [sortDirection, setSortDirection] = useState<SortDirection>('asc');
  // Which fields show under an object's name in the list; persisted across sessions.
  const [displayFields, setDisplayFields] = useState<GeoObjectDisplayField[]>(
    loadGeoObjectDisplayFields,
  );
  // The fixed end of a Shift-click range: the last item clicked without Shift,
  // or the anchor pinned by the first Shift-click in a run. Stored as an id
  // (not index) so it survives resorting/filtering; resolved against
  // sortedGeoObjects at click time.
  const [anchorId, setAnchorId] = useState<string | null>(null);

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

  // Plain click selects just this item; Ctrl/Cmd-click toggles it. Shift-click
  // selects the range from the anchor (the last plain/ctrl-clicked item, or
  // the map's current focus) to this item, replacing the selection; Ctrl/Cmd
  // + Shift-click unions that range into the existing selection instead. The
  // anchor doesn't move on Shift-click, so repeated Shift-clicks extend or
  // shrink the same range.
  const onItemClick = (e: MouseEvent, o: GeoObject) => {
    const clickedIndex = sortedGeoObjects.findIndex((g) => g.uuid === o.uuid);
    if (clickedIndex === -1) return;

    if (e.shiftKey) {
      const candidateAnchorId = anchorId ?? focusedId ?? o.uuid;
      let anchorIndex = sortedGeoObjects.findIndex((g) => g.uuid === candidateAnchorId);
      if (anchorIndex === -1) anchorIndex = clickedIndex; // stale/filtered/deleted anchor

      const step = anchorIndex <= clickedIndex ? 1 : -1;
      const rangeIds: string[] = [];
      for (let i = anchorIndex; i !== clickedIndex + step; i += step) {
        rangeIds.push(sortedGeoObjects[i]!.uuid);
      }

      if (e.ctrlKey || e.metaKey) {
        // Move the range's ids to the end so the clicked item stays the map
        // "focus", mirroring toggleSelectedGeoObject's append-to-end.
        const rest = selectedGeoObjects.filter((id) => !rangeIds.includes(id));
        setSelectedGeoObjects([...rest, ...rangeIds]);
      } else {
        setSelectedGeoObjects(rangeIds);
      }
      // Pin the anchor to whatever was actually used; a no-op once it's
      // already pinned there.
      setAnchorId(sortedGeoObjects[anchorIndex]!.uuid);
    } else if (e.ctrlKey || e.metaKey) {
      toggleSelectedGeoObject(o.uuid);
      setAnchorId(o.uuid);
    } else {
      setSelectedGeoObjects([o.uuid]);
      setAnchorId(o.uuid);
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
          ? `Delete "${objects[0]!.name}"? This cannot be undone.`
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

  const toggleGroupFilter = (name: string) => {
    const groups = geoObjectGroupFilter.groups.includes(name)
      ? geoObjectGroupFilter.groups.filter((g) => g !== name)
      : [...geoObjectGroupFilter.groups, name];
    setGeoObjectGroupFilter({ ...geoObjectGroupFilter, groups });
  };

  const toggleUngroupedFilter = () =>
    setGeoObjectGroupFilter({
      ...geoObjectGroupFilter,
      ungrouped: !geoObjectGroupFilter.ungrouped,
    });

  const clearGroupFilter = () => setGeoObjectGroupFilter(NO_GEO_OBJECT_GROUP_FILTER);

  const toggleDisplayField = (field: GeoObjectDisplayField) => {
    const next = displayFields.includes(field)
      ? displayFields.filter((f) => f !== field)
      : [...displayFields, field];
    setDisplayFields(next);
    saveGeoObjectDisplayFields(next);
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

  const onLookUpAddresses = async (objects: GeoObject[]) => {
    const ok = await confirm({
      title: 'Look up addresses',
      message:
        objects.length === 1
          ? `Replace the address of ${objects.length} geo object with the nearest address the address server knows for its position?`
          : `Replace the address of ${objects.length} geo objects with the nearest address the address server knows for each one's position?`,
      confirmLabel: 'Look up',
    });
    if (!ok) return;
    setActionError(null);
    setActionNotice(null);
    setLookingUpAddresses(true);
    try {
      const notFound = await lookUpGeoObjectAddresses(objects.map((o) => o.uuid));
      if (notFound > 0) {
        setActionNotice(
          notFound === 1
            ? `No address was found near ${notFound} geo object; it was left unchanged.`
            : `No address was found near ${notFound} geo objects; they were left unchanged.`,
        );
      }
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
    } finally {
      setLookingUpAddresses(false);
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
            <Tooltip title="Create new geo object">
              <span>
                <IconButton
                  size="small"
                  aria-label="Create new geo object"
                  disabled={!canEditGeoObjects}
                  onClick={onCreateObject}
                  color={'primary'}
                >
                  <SymbolIcon name="add_location_alt" />
                </IconButton>
              </span>
            </Tooltip>
            <Tooltip title="Sort">
              <IconButton
                size="small"
                aria-label="Sort geo objects"
                aria-haspopup="menu"
                onClick={(e) => setSortAnchor(e.currentTarget)}
                color={'primary'}
              >
                <SymbolIcon name="sort" />
              </IconButton>
            </Tooltip>
            <Tooltip title="Filter">
              <IconButton
                size="small"
                aria-label="Filter geo objects"
                aria-haspopup="menu"
                onClick={(e) => setFilterAnchor(e.currentTarget)}
                color={'primary'}
              >
                <Badge
                  variant="dot"
                  color="primary"
                  invisible={!isGeoObjectGroupFilterActive(geoObjectGroupFilter)}
                >
                  <SymbolIcon name="filter_alt" />
                </Badge>
              </IconButton>
            </Tooltip>
            <Tooltip title="Display">
              <IconButton
                size="small"
                aria-label="Choose fields shown in the list"
                aria-haspopup="menu"
                onClick={(e) => setDisplayAnchor(e.currentTarget)}
                color={'primary'}
              >
                <SymbolIcon name="view_list" />
              </IconButton>
            </Tooltip>
            <Tooltip title="More actions">
              <IconButton
                size="small"
                aria-label="More actions"
                aria-haspopup="menu"
                onClick={(e) => setMenuAnchor(e.currentTarget)}
                color={'primary'}
              >
                <SymbolIcon name="more_vert" />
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
          <Menu
            anchorEl={filterAnchor}
            open={filterAnchor != null}
            onClose={() => setFilterAnchor(null)}
          >
            {geoObjectGroups.map((g) => (
              <MenuItem
                key={g.name}
                selected={geoObjectGroupFilter.groups.includes(g.name)}
                onClick={() => toggleGroupFilter(g.name)}
              >
                {geoObjectGroupFilter.groups.includes(g.name) && (
                  <ListItemIcon>
                    <SymbolIcon name="check" fontSize="small" />
                  </ListItemIcon>
                )}
                <ListItemText inset={!geoObjectGroupFilter.groups.includes(g.name)}>
                  {g.name}
                </ListItemText>
              </MenuItem>
            ))}
            {geoObjectGroups.length > 0 && <Divider />}
            <MenuItem selected={geoObjectGroupFilter.ungrouped} onClick={toggleUngroupedFilter}>
              {geoObjectGroupFilter.ungrouped && (
                <ListItemIcon>
                  <SymbolIcon name="check" fontSize="small" />
                </ListItemIcon>
              )}
              <ListItemText inset={!geoObjectGroupFilter.ungrouped}>Ungrouped</ListItemText>
            </MenuItem>
            <Divider />
            <MenuItem
              disabled={!isGeoObjectGroupFilterActive(geoObjectGroupFilter)}
              onClick={() => {
                clearGroupFilter();
                setFilterAnchor(null);
              }}
            >
              Clear
            </MenuItem>
          </Menu>
          <Menu
            anchorEl={displayAnchor}
            open={displayAnchor != null}
            onClose={() => setDisplayAnchor(null)}
          >
            {GEO_OBJECT_DISPLAY_FIELD_OPTIONS.map(({ key, label }) => (
              <MenuItem
                key={key}
                selected={displayFields.includes(key)}
                onClick={() => toggleDisplayField(key)}
              >
                {displayFields.includes(key) && (
                  <ListItemIcon>
                    <SymbolIcon name="check" fontSize="small" />
                  </ListItemIcon>
                )}
                <ListItemText inset={!displayFields.includes(key)}>{label}</ListItemText>
              </MenuItem>
            ))}
          </Menu>
          <Menu anchorEl={menuAnchor} open={menuAnchor != null} onClose={() => setMenuAnchor(null)}>
            <MenuItem
              disabled={!canEditGeoObjects}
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
            <MenuItem onClick={() => setShowGeoObjectsOnMap(!showGeoObjectsOnMap)}>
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
              <Tooltip title="Edit selected objects' address">
                <span>
                  <IconButton
                    size={'small'}
                    disabled={!canEditGeoObjects}
                    aria-haspopup="menu"
                    color="warning"
                    onClick={() => setAddressDialogOpen(true)}
                  >
                    <SymbolIcon name="edit_road" />
                  </IconButton>
                </span>
              </Tooltip>
              {addressServerAvailable && (
                <Tooltip title="Look up nearest address for selected objects">
                  <span>
                    <IconButton
                      size={'small'}
                      disabled={!canEditGeoObjects || lookingUpAddresses}
                      color="warning"
                      aria-label="Look up nearest address for selected objects"
                      onClick={() => void onLookUpAddresses(checkedObjects)}
                    >
                      <SymbolIcon name="travel_explore" />
                    </IconButton>
                  </span>
                </Tooltip>
              )}
              <Tooltip title="Add to group">
                <span>
                  <IconButton
                    size={'small'}
                    disabled={!canEditGeoObjects || geoObjectGroups.length === 0}
                    aria-haspopup="menu"
                    color={'primary'}
                    onClick={(e) => setAddToGroupAnchor(e.currentTarget)}
                  >
                    <SymbolIcon name="workspaces" />
                  </IconButton>
                </span>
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
              <Tooltip title="Delete selected objects">
                <span>
                  <IconButton
                    size={'small'}
                    disabled={!canDeleteGeoObjects}
                    aria-label="Delete selected objects"
                    color="error"
                    onClick={() => void onDeleteObjects(checkedObjects)}
                  >
                    <SymbolIcon name="delete" />
                  </IconButton>
                </span>
              </Tooltip>
            </>
          )}
        </div>
        {map && <SyncedMapNotice map={map} />}
        <ErrorBanner message={actionError} />
        {actionNotice && (
          <Alert severity="info" onClose={() => setActionNotice(null)}>
            {actionNotice}
          </Alert>
        )}
        <List dense disablePadding className="geo-objects-sidebar__list">
          {sortedGeoObjects.map((o) => {
            const lines = geoObjectDisplayLines(o, displayFields);
            return (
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
                      disabled={!canEditGeoObjects}
                    >
                      <SymbolIcon name="edit" />
                    </IconButton>
                    <IconButton
                      onClick={() => void onDeleteObjects([o])}
                      aria-label="Delete"
                      color={'error'}
                      disabled={!canDeleteGeoObjects}
                    >
                      <SymbolIcon name="delete" />
                    </IconButton>
                  </>
                }
              >
                <ListItemButton
                  className="geo-objects-sidebar__item"
                  selected={selectedSet.has(o.uuid)}
                  ref={o.uuid === focusedId ? focusedItemRef : undefined}
                  onClick={(e) => onItemClick(e, o)}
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
                      slotProps={{
                        input: {
                          'aria-label': `Select ${o.name}`,
                        },
                      }}
                    />
                  </ListItemIcon>
                  <ListItemText
                    primary={o.name}
                    secondary={
                      lines.length > 0 &&
                      lines.map((line, i) => (
                        <span key={i}>
                          {i > 0 && <br />}
                          {line}
                        </span>
                      ))
                    }
                  />
                </ListItemButton>
              </ListItem>
            );
          })}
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
