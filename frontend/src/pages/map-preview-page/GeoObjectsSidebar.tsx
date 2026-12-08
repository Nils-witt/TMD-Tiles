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
import AddLocationAltIcon from '@mui/icons-material/AddLocationAlt';
import CheckIcon from '@mui/icons-material/Check';
import EditIcon from '@mui/icons-material/Edit';
import DeleteIcon from '@mui/icons-material/Delete';
import EditRoadIcon from '@mui/icons-material/EditRoad';
import FilterAltIcon from '@mui/icons-material/FilterAlt';
import MoreVertIcon from '@mui/icons-material/MoreVert';
import SortIcon from '@mui/icons-material/Sort';
import TravelExploreIcon from '@mui/icons-material/TravelExplore';
import ViewListIcon from '@mui/icons-material/ViewList';
import WorkspacesIcon from '@mui/icons-material/Workspaces';
import { useTranslation } from 'react-i18next';
import { useMap } from '../../hooks/useMap.ts';
import GeoObjectDialog from '../../features/maps/GeoObjectDialog.tsx';
import GeoObjectGroupsDialog from '../../features/maps/GeoObjectGroupsDialog.tsx';
import GeoObjectsAddressDialog from '../../features/maps/GeoObjectsAddressDialog.tsx';
import GeoObjectsImportDialog from '../../features/maps/GeoObjectsImportDialog.tsx';
import { geoObjectsToCsv } from '../../features/maps/geoObjectsCsv.ts';
import {
  geoObjectSortOptions,
  isGeoObjectGroupFilterActive,
  NO_GEO_OBJECT_GROUP_FILTER,
  sortGeoObjects,
  type GeoObjectSortKey,
} from '../../features/maps/geoObjectSort.ts';
import {
  geoObjectDisplayFieldOptions,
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
import { isSyncedMap } from '../../features/maps/syncedMap.ts';

export default function GeoObjectsSidebar() {
  const { t } = useTranslation();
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
  // A synced map's geo objects come from its remote, so they can't be changed here.
  const readOnly = isSyncedMap(map);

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
      title:
        objects.length === 1
          ? t('geoObjectsSidebar.deleteOneTitle')
          : t('geoObjectsSidebar.deleteManyTitle'),
      message:
        objects.length === 1
          ? t('geoObjectsSidebar.deleteOneMessage', { name: objects[0]!.name })
          : t('geoObjectsSidebar.deleteManyMessage', { count: objects.length }),
      confirmLabel: t('common.delete'),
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
      title: t('geoObjectsSidebar.lookUpAddressesTitle'),
      message: t('geoObjectsSidebar.lookUpAddressesMessage', { count: objects.length }),
      confirmLabel: t('geoObjectsSidebar.lookUpAddressesConfirm'),
    });
    if (!ok) return;
    setActionError(null);
    setActionNotice(null);
    setLookingUpAddresses(true);
    try {
      const notFound = await lookUpGeoObjectAddresses(objects.map((o) => o.uuid));
      if (notFound > 0) {
        setActionNotice(t('geoObjectsSidebar.lookUpAddressesNotFound', { count: notFound }));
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
            label={t('common.search')}
            value={geoObjectFilter}
            onChange={(e) => setGeoObjectFilter(e.target.value)}
            size={'small'}
          />
          <div className="geo-objects-sidebar__header-actions">
            <Tooltip title={t('geoObjectsSidebar.createNew')}>
              <IconButton
                size="small"
                aria-label={t('geoObjectsSidebar.createNew')}
                disabled={readOnly}
                onClick={onCreateObject}
                color={'primary'}
              >
                <AddLocationAltIcon />
              </IconButton>
            </Tooltip>
            <Tooltip title={t('geoObjectsSidebar.sort')}>
              <IconButton
                size="small"
                aria-label={t('geoObjectsSidebar.sortAria')}
                aria-haspopup="menu"
                onClick={(e) => setSortAnchor(e.currentTarget)}
                color={'primary'}
              >
                <SortIcon />
              </IconButton>
            </Tooltip>
            <Tooltip title={t('geoObjectsSidebar.filter')}>
              <IconButton
                size="small"
                aria-label={t('geoObjectsSidebar.filterAria')}
                aria-haspopup="menu"
                onClick={(e) => setFilterAnchor(e.currentTarget)}
                color={'primary'}
              >
                <Badge
                  variant="dot"
                  color="primary"
                  invisible={!isGeoObjectGroupFilterActive(geoObjectGroupFilter)}
                >
                  <FilterAltIcon />
                </Badge>
              </IconButton>
            </Tooltip>
            <Tooltip title={t('geoObjectsSidebar.display')}>
              <IconButton
                size="small"
                aria-label={t('geoObjectsSidebar.displayAria')}
                aria-haspopup="menu"
                onClick={(e) => setDisplayAnchor(e.currentTarget)}
                color={'primary'}
              >
                <ViewListIcon />
              </IconButton>
            </Tooltip>
            <Tooltip title={t('geoObjectsSidebar.moreActions')}>
              <IconButton
                size="small"
                aria-label={t('geoObjectsSidebar.moreActions')}
                aria-haspopup="menu"
                onClick={(e) => setMenuAnchor(e.currentTarget)}
                color={'primary'}
              >
                <MoreVertIcon />
              </IconButton>
            </Tooltip>
          </div>
          <Menu anchorEl={sortAnchor} open={sortAnchor != null} onClose={() => setSortAnchor(null)}>
            {geoObjectSortOptions(t).map(({ key, label }) => (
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
              {t('geoObjectsSidebar.ascending')}
            </MenuItem>
            <MenuItem
              selected={sortDirection === 'desc'}
              onClick={() => {
                setSortDirection('desc');
                setSortAnchor(null);
              }}
            >
              {t('geoObjectsSidebar.descending')}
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
                    <CheckIcon fontSize="small" />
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
                  <CheckIcon fontSize="small" />
                </ListItemIcon>
              )}
              <ListItemText inset={!geoObjectGroupFilter.ungrouped}>
                {t('geoObjectsSidebar.ungrouped')}
              </ListItemText>
            </MenuItem>
            <Divider />
            <MenuItem
              disabled={!isGeoObjectGroupFilterActive(geoObjectGroupFilter)}
              onClick={() => {
                clearGroupFilter();
                setFilterAnchor(null);
              }}
            >
              {t('common.clear')}
            </MenuItem>
          </Menu>
          <Menu
            anchorEl={displayAnchor}
            open={displayAnchor != null}
            onClose={() => setDisplayAnchor(null)}
          >
            {geoObjectDisplayFieldOptions(t).map(({ key, label }) => (
              <MenuItem
                key={key}
                selected={displayFields.includes(key)}
                onClick={() => toggleDisplayField(key)}
              >
                {displayFields.includes(key) && (
                  <ListItemIcon>
                    <CheckIcon fontSize="small" />
                  </ListItemIcon>
                )}
                <ListItemText inset={!displayFields.includes(key)}>{label}</ListItemText>
              </MenuItem>
            ))}
          </Menu>
          <Menu anchorEl={menuAnchor} open={menuAnchor != null} onClose={() => setMenuAnchor(null)}>
            <MenuItem
              disabled={readOnly}
              onClick={() => {
                setMenuAnchor(null);
                setImportDialogOpen(true);
              }}
            >
              {t('geoObjectsSidebar.importCsv')}
            </MenuItem>
            <MenuItem onClick={onExportCsv} disabled={exportObjects.length === 0}>
              {checkedObjects.length > 0
                ? t('geoObjectsSidebar.exportSelected', { count: checkedObjects.length })
                : t('geoObjectsSidebar.exportAll', { count: geoObjects.length })}
            </MenuItem>
            <Divider />
            <MenuItem
              onClick={() => {
                setMenuAnchor(null);
                setGroupsDialogOpen(true);
              }}
            >
              {t('geoObjectsSidebar.manageGroups')}
            </MenuItem>
            <MenuItem onClick={() => setShowGeoObjectsOnMap(!showGeoObjectsOnMap)}>
              {showGeoObjectsOnMap
                ? t('geoObjectsSidebar.hideOnMap')
                : t('geoObjectsSidebar.showOnMap')}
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
            slotProps={{ input: { 'aria-label': t('geoObjectsSidebar.selectAllShown') } }}
          />
          <span className="geo-objects-sidebar__selection-label">
            {checkedObjects.length > 0
              ? t('geoObjectsSidebar.selectedCount', { count: checkedObjects.length })
              : t('geoObjectsSidebar.selectAll')}
          </span>
          {checkedObjects.length > 0 && (
            <>
              <Tooltip title={t('geoObjectsSidebar.editAddress')}>
                <IconButton
                  size={'small'}
                  disabled={readOnly}
                  aria-haspopup="menu"
                  color="warning"
                  onClick={() => setAddressDialogOpen(true)}
                >
                  <EditRoadIcon />
                </IconButton>
              </Tooltip>
              {addressServerAvailable && (
                <Tooltip title={t('geoObjectsSidebar.lookUpAddresses')}>
                  <span>
                    <IconButton
                      size={'small'}
                      disabled={readOnly || lookingUpAddresses}
                      color="warning"
                      aria-label={t('geoObjectsSidebar.lookUpAddresses')}
                      onClick={() => void onLookUpAddresses(checkedObjects)}
                    >
                      <TravelExploreIcon />
                    </IconButton>
                  </span>
                </Tooltip>
              )}
              <Tooltip title={t('geoObjectsSidebar.addToGroup')}>
                <IconButton
                  size={'small'}
                  disabled={readOnly || geoObjectGroups.length === 0}
                  aria-haspopup="menu"
                  color={'primary'}
                  onClick={(e) => setAddToGroupAnchor(e.currentTarget)}
                >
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
              <Tooltip title={t('geoObjectsSidebar.deleteSelected')}>
                <IconButton
                  size={'small'}
                  disabled={readOnly}
                  aria-haspopup="menu"
                  color="error"
                  onClick={() => void onDeleteObjects(checkedObjects)}
                >
                  <DeleteIcon />
                </IconButton>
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
                      aria-label={t('common.edit')}
                      color={'warning'}
                      disabled={readOnly}
                    >
                      <EditIcon />
                    </IconButton>
                    <IconButton
                      onClick={() => void onDeleteObjects([o])}
                      aria-label={t('common.delete')}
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
                          'aria-label': t('geoObjectsSidebar.selectAria', { name: o.name }),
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
                secondary={t('geoObjectsSidebar.empty')}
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
