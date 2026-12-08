import { type ReactNode, useCallback, useMemo, useState } from 'react';
import { type QueryObserverResult, useQueries, useQueryClient } from '@tanstack/react-query';
import { useMaps } from '../hooks/useMaps.ts';
import type {
  GeoObject,
  GeoObjectGroup,
  MapLayer,
  MapLayerContent,
  MapLayerData,
  MapVersion,
} from '../api/types.ts';
import { errorMessage } from '../lib/errors';
import { geoObjectAddress } from '../lib/address.ts';
import { concurrencyLimiter } from '../lib/concurrency.ts';
import { useApi } from '../hooks/useApi.ts';
import { queryKeys } from '../api/queryKeys.ts';
import { useApiQuery } from '../hooks/useApiQuery.ts';
import { MapContext, type MapData } from './MapContext.ts';
import type { GeoObjectImportItem } from '../features/maps/geoObjectsCsv.ts';
import {
  filterGeoObjects,
  NO_GEO_OBJECT_GROUP_FILTER,
  type GeoObjectGroupFilter,
} from '../features/maps/geoObjectSort.ts';
import { layerColor } from '../features/maps/layerColors.ts';
import { draftDocument } from '../features/maps/layerDraft.ts';
import { useLayerDraft } from '../features/maps/useLayerDraft.ts';

type MapsProviderProps = {
  children: ReactNode;
  uuid: string | null;
};

const NO_VERSIONS: MapVersion[] = [];
const NO_GEO_OBJECTS: GeoObject[] = [];
const NO_SELECTION: string[] = [];
const NO_LAYERS: MapLayer[] = [];
const NO_LAYER_NAMES: string[] = [];
const NO_GEO_OBJECT_GROUPS: GeoObjectGroup[] = [];
/** How many address lookups a bulk lookup sends at once. */
const ADDRESS_LOOKUP_CONCURRENCY = 4;

// Module-level so its identity is stable: react-query then only recombines
// when a layer's query result changes, and `loadedLayers` keeps its identity
// (the map only redraws its layers when that changes).
function combineLayerData(results: QueryObserverResult<MapLayerContent, Error>[]) {
  return {
    loadedLayers: results.flatMap((r) => (r.data ? [r.data] : [])),
    error: results.find((r) => r.error)?.error ?? null,
  };
}

// Versions and geo objects are queries keyed by map (and version), so
// switching map or version shows nothing stale and a late response can't land
// in the wrong list. Only the user's own selections are kept here, together
// with the key they were made for and used only while that key is current.
export function MapProvider({ children, uuid }: MapsProviderProps) {
  const { maps, loading: mapsLoading } = useMaps();
  const api = useApi();

  const map = useMemo(() => {
    if (!uuid) return undefined;
    return maps.find((m) => m.uuid === uuid);
  }, [maps, uuid]);
  // Keyed on primitives: `map` is a new object after every maps reload, which
  // must not reset what the user has selected.
  const mapUuid = map?.uuid ?? null;
  const currentVersion = map?.currentVersion ?? null;

  // ---- versions ----------------------------------------------------------

  const {
    data: versions,
    error: versionsError,
    reload: reloadVersionsAsync,
  } = useApiQuery(
    {
      queryKey: queryKeys.mapVersions(mapUuid ?? '', currentVersion),
      queryFn: () => api.listMapVersions(mapUuid!),
      enabled: !!mapUuid,
    },
    NO_VERSIONS,
  );
  const reloadVersions = useCallback(() => void reloadVersionsAsync(), [reloadVersionsAsync]);

  const [versionChoice, setVersionChoice] = useState<{
    mapUuid: string | null;
    version: string;
  } | null>(null);
  const chosenVersion = versionChoice?.mapUuid === mapUuid ? versionChoice.version : null;
  const selectedVersion = useMemo(
    () =>
      versions.find((v) => v.version === chosenVersion) ??
      versions.find((v) => v.version === currentVersion) ??
      null,
    [versions, chosenVersion, currentVersion],
  );
  const selectedVersionId = selectedVersion?.version ?? null;

  const setSelectedVersion = useCallback(
    (version: MapVersion | null) =>
      setVersionChoice(version ? { mapUuid, version: version.version } : null),
    [mapUuid],
  );

  // ---- geo objects -------------------------------------------------------

  const {
    data: geoObjects,
    error: geoObjectsError,
    reload: reloadGeoObjects,
  } = useApiQuery(
    {
      queryKey: queryKeys.geoObjects(mapUuid ?? '', selectedVersionId ?? ''),
      queryFn: () => api.listGeoObjects(mapUuid!, selectedVersionId!),
      enabled: !!mapUuid && !!selectedVersionId,
    },
    NO_GEO_OBJECTS,
  );

  const [geoObjectFilter, setGeoObjectFilter] = useState('');
  const [geoObjectGroupFilter, setGeoObjectGroupFilter] = useState<GeoObjectGroupFilter>(
    NO_GEO_OBJECT_GROUP_FILTER,
  );
  const filteredGeoObjects = useMemo(
    () => filterGeoObjects(geoObjects, geoObjectFilter, geoObjectGroupFilter),
    [geoObjects, geoObjectFilter, geoObjectGroupFilter],
  );

  const [showGeoObjectsOnMap, setShowGeoObjectsOnMap] = useState(false);

  const geoKey = mapUuid && selectedVersionId ? `${mapUuid}/${selectedVersionId}` : null;
  // In selection order, so the last entry is the one the map centers on.
  const [geoSelection, setGeoSelection] = useState<{ key: string; uuids: string[] } | null>(null);
  const selectedGeoObjects = useMemo(() => {
    if (geoSelection?.key !== geoKey) return NO_SELECTION;
    // Ids of objects that no longer exist (deleted elsewhere) are not selected.
    const existing = new Set(geoObjects.map((o) => o.uuid));
    const ids = geoSelection.uuids.filter((id) => existing.has(id));
    return ids.length > 0 ? ids : NO_SELECTION;
  }, [geoSelection, geoKey, geoObjects]);
  const setSelectedGeoObjects = useCallback(
    (geoObjectIds: string[]) =>
      setGeoSelection(
        geoKey && geoObjectIds.length > 0
          ? { key: geoKey, uuids: [...new Set(geoObjectIds)] }
          : null,
      ),
    [geoKey],
  );
  const toggleSelectedGeoObject = useCallback(
    (geoObjectId: string) => {
      if (!geoKey) return;
      setGeoSelection((sel) => {
        const current = sel?.key === geoKey ? sel.uuids : [];
        const uuids = current.includes(geoObjectId)
          ? current.filter((id) => id !== geoObjectId)
          : [...current, geoObjectId];
        return uuids.length > 0 ? { key: geoKey, uuids } : null;
      });
    },
    [geoKey],
  );

  // ---- geo object groups ---------------------------------------------------

  const {
    data: geoObjectGroups,
    error: geoObjectGroupsError,
    reload: reloadGeoObjectGroups,
  } = useApiQuery(
    {
      queryKey: queryKeys.geoObjectGroups(mapUuid ?? '', selectedVersionId ?? ''),
      queryFn: () => api.listGeoObjectGroups(mapUuid!, selectedVersionId!),
      enabled: !!mapUuid && !!selectedVersionId,
    },
    NO_GEO_OBJECT_GROUPS,
  );

  // Without a color of its own, a group's color follows its place in the
  // version's list, same as layerColors (see setLayerColor above).
  const geoObjectGroupColors = useMemo(
    () => Object.fromEntries(geoObjectGroups.map((g, i) => [g.name, g.color ?? layerColor(i)])),
    [geoObjectGroups],
  );

  const suggestGeoObjectGroupColor = useCallback(
    (name: string) => geoObjectGroupColors[name] ?? layerColor(geoObjectGroups.length),
    [geoObjectGroupColors, geoObjectGroups.length],
  );

  const saveGeoObjectGroup = useCallback(
    async (name: string, color?: string) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      await api.putGeoObjectGroup(mapUuid, selectedVersionId, name, color);
      await reloadGeoObjectGroups();
    },
    [api, mapUuid, selectedVersionId, reloadGeoObjectGroups],
  );

  const setGeoObjectGroupColorAction = useCallback(
    async (name: string, color: string) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      await api.setGeoObjectGroupColor(mapUuid, selectedVersionId, name, color);
      await reloadGeoObjectGroups();
    },
    [api, mapUuid, selectedVersionId, reloadGeoObjectGroups],
  );

  const deleteGeoObjectGroup = useCallback(
    async (name: string) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      await api.deleteGeoObjectGroup(mapUuid, selectedVersionId, name);
      // The group's geo objects lose it (ungrouped, not deleted): refresh both.
      await Promise.all([reloadGeoObjectGroups(), reloadGeoObjects()]);
    },
    [api, mapUuid, selectedVersionId, reloadGeoObjectGroups, reloadGeoObjects],
  );

  // ---- layers ------------------------------------------------------------

  const queryClient = useQueryClient();

  const {
    data: layers,
    error: layersError,
    reload: reloadLayers,
  } = useApiQuery(
    {
      queryKey: queryKeys.mapLayers(mapUuid ?? '', selectedVersionId ?? ''),
      queryFn: () => api.listMapLayers(mapUuid!, selectedVersionId!),
      enabled: !!mapUuid && !!selectedVersionId,
    },
    NO_LAYERS,
  );

  const [layerVisibility, setLayerVisibility] = useState<{ key: string; names: string[] } | null>(
    null,
  );
  const visibleLayers = useMemo(() => {
    if (layerVisibility?.key !== geoKey) return NO_LAYER_NAMES;
    // Layers that no longer exist (deleted elsewhere) are not shown.
    const existing = new Set(layers.map((l) => l.name));
    const names = layerVisibility.names.filter((n) => existing.has(n));
    return names.length > 0 ? names : NO_LAYER_NAMES;
  }, [layerVisibility, geoKey, layers]);

  const toggleLayerVisible = useCallback(
    (name: string) => {
      if (!geoKey) return;
      setLayerVisibility((cur) => {
        const names = cur?.key === geoKey ? cur.names : [];
        return {
          key: geoKey,
          names: names.includes(name) ? names.filter((n) => n !== name) : [...names, name],
        };
      });
    },
    [geoKey],
  );

  // A layer's document is only downloaded once it is shown.
  const { loadedLayers, error: layerDataError } = useQueries({
    queries: visibleLayers.map((name) => ({
      queryKey: queryKeys.mapLayer(mapUuid ?? '', selectedVersionId ?? '', name),
      queryFn: async (): Promise<MapLayerContent> => ({
        name,
        data: await api.getMapLayer(mapUuid!, selectedVersionId!, name),
      }),
    })),
    combine: combineLayerData,
  });

  // Without a color of its own, a layer's color follows its place in the
  // version's list, not in the shown layers, so it doesn't change when other
  // layers are shown or hidden.
  const layerColors = useMemo(
    () => Object.fromEntries(layers.map((l, i) => [l.name, l.color ?? layerColor(i)])),
    [layers],
  );

  const setLayerColor = useCallback(
    async (name: string, color: string) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      await api.setMapLayerColor(mapUuid, selectedVersionId, name, color);
      await reloadLayers();
    },
    [api, mapUuid, selectedVersionId, reloadLayers],
  );

  const suggestLayerColor = useCallback(
    (name: string) => layerColors[name] ?? layerColor(layers.length),
    [layerColors, layers.length],
  );

  const layerData = useMemo<MapLayerData[]>(
    () => loadedLayers.map((l) => ({ ...l, color: layerColors[l.name] ?? layerColor(0) })),
    [loadedLayers, layerColors],
  );

  const saveLayer = useCallback(
    async (name: string, geoJson: string, color?: string) => {
      if (!mapUuid || !selectedVersionId || !geoKey) throw new Error('No map version selected');
      await api.putMapLayer(mapUuid, selectedVersionId, name, geoJson, color);
      // Replaced content must not be served from the cache when the layer is shown.
      await queryClient.invalidateQueries({
        queryKey: queryKeys.mapLayer(mapUuid, selectedVersionId, name),
      });
      await reloadLayers();
      setLayerVisibility((cur) => {
        const names = cur?.key === geoKey ? cur.names : [];
        return { key: geoKey, names: names.includes(name) ? names : [...names, name] };
      });
    },
    [api, mapUuid, selectedVersionId, geoKey, queryClient, reloadLayers],
  );

  const deleteLayer = useCallback(
    async (name: string) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      await api.deleteMapLayer(mapUuid, selectedVersionId, name);
      queryClient.removeQueries({ queryKey: queryKeys.mapLayer(mapUuid, selectedVersionId, name) });
      await reloadLayers();
    },
    [api, mapUuid, selectedVersionId, queryClient, reloadLayers],
  );

  const layerDraft = useLayerDraft(geoKey);
  const { draft, edit: startEditingLayer, discard: discardLayerDraft } = layerDraft;

  const editLayer = useCallback(
    async (name: string) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      // Straight from the server, not from what may be cached: edits start from the latest.
      startEditingLayer(name, await api.getMapLayer(mapUuid, selectedVersionId, name));
    },
    [api, mapUuid, selectedVersionId, startEditingLayer],
  );

  const saveLayerDraft = useCallback(
    async (name: string, color?: string) => {
      if (!draft) throw new Error('Nothing is being drawn');
      await saveLayer(name, JSON.stringify(draftDocument(draft)), color);
      discardLayerDraft();
    },
    [draft, saveLayer, discardLayerDraft],
  );

  const saveGeoObject = useCallback(
    async (geoObject: Partial<GeoObject>) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      if (geoObject.uuid) {
        await api.updateGeoObject(mapUuid, selectedVersionId, geoObject.uuid, geoObject);
      } else {
        await api.createGeoObject(mapUuid, selectedVersionId, geoObject);
      }
      // Resolves once the list is fresh, so a dialog closes onto current data.
      await reloadGeoObjects();
    },
    [api, mapUuid, selectedVersionId, reloadGeoObjects],
  );

  // Runs `op` for every item, reloads the list even after a partial failure so
  // it shows what is really left, and reports the failures as one error.
  // `onSettled` gets the items whose `op` succeeded, before the reload.
  const runBulk = useCallback(
    async <T,>(
      items: T[],
      op: (item: T) => Promise<unknown>,
      failureLabel: string,
      onSettled?: (succeeded: T[]) => void,
    ) => {
      const results = await Promise.allSettled(items.map(op));
      onSettled?.(items.filter((_, i) => results[i]!.status === 'fulfilled'));
      await reloadGeoObjects();
      const failed = results.filter((r): r is PromiseRejectedResult => r.status === 'rejected');
      if (failed.length > 0) {
        const reason = failed[0]!.reason;
        const detail = reason instanceof Error ? reason.message : String(reason);
        throw new Error(
          items.length === 1
            ? detail
            : `${failed.length} of ${items.length} ${failureLabel} failed: ${detail}`,
        );
      }
    },
    [reloadGeoObjects],
  );

  const deleteGeoObjects = useCallback(
    async (geoObjectIds: string[]) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      await runBulk(
        geoObjectIds,
        (id) => api.deleteGeoObject(mapUuid, selectedVersionId, id),
        'deletions',
        (deleted) =>
          setGeoSelection((sel) => {
            if (!sel) return sel;
            const uuids = sel.uuids.filter((id) => !deleted.includes(id));
            return uuids.length > 0 ? { ...sel, uuids } : null;
          }),
      );
    },
    [api, mapUuid, selectedVersionId, runBulk],
  );

  // Updates go out as the current object with `fields` on top, because the API
  // replaces the whole object.
  const updateMerged = useCallback(
    (id: string, fields: Partial<GeoObject>) => {
      const current = geoObjects.find((o) => o.uuid === id);
      if (!current) return Promise.reject(new Error('Geo object no longer exists'));
      return api.updateGeoObject(mapUuid!, selectedVersionId!, id, { ...current, ...fields });
    },
    [api, mapUuid, selectedVersionId, geoObjects],
  );

  const patchGeoObjects = useCallback(
    async (geoObjectIds: string[], patch: Partial<GeoObject>) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      await runBulk(geoObjectIds, (id) => updateMerged(id, patch), 'updates');
    },
    [mapUuid, selectedVersionId, runBulk, updateMerged],
  );

  const importGeoObjects = useCallback(
    async (items: GeoObjectImportItem[]) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      await runBulk(
        items,
        (item) =>
          item.uuid
            ? updateMerged(item.uuid, item.fields)
            : api.createGeoObject(mapUuid, selectedVersionId, item.fields),
        'rows',
      );
    },
    [api, mapUuid, selectedVersionId, runBulk, updateMerged],
  );

  // Unlike patchGeoObjects, the patch isn't the same for every object: each
  // one keeps its own existing groups plus groupName, so updateMerged (a
  // single shared `fields`) doesn't fit.
  const addGeoObjectsToGroup = useCallback(
    async (geoObjectIds: string[], groupName: string) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      await runBulk(
        geoObjectIds,
        (id) => {
          const current = geoObjects.find((o) => o.uuid === id);
          if (!current) return Promise.reject(new Error('Geo object no longer exists'));
          const groups = current.groups?.includes(groupName)
            ? current.groups
            : [...(current.groups ?? []), groupName];
          return api.updateGeoObject(mapUuid, selectedVersionId, id, { ...current, groups });
        },
        'updates',
      );
    },
    [api, mapUuid, selectedVersionId, geoObjects, runBulk],
  );

  const lookUpGeoObjectAddresses = useCallback(
    async (geoObjectIds: string[]) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      // Spares the address server a burst of one lookup per selected object.
      const lookUp = concurrencyLimiter(ADDRESS_LOOKUP_CONCURRENCY);
      let notFound = 0;
      await runBulk(
        geoObjectIds,
        async (id) => {
          const current = geoObjects.find((o) => o.uuid === id);
          if (!current) throw new Error('Geo object no longer exists');
          const [nearest] = await lookUp(() =>
            api.reverseGeocode(current.latitude, current.longitude, 1),
          );
          if (!nearest) {
            notFound++;
            return;
          }
          await updateMerged(id, geoObjectAddress(nearest));
        },
        'lookups',
      );
      return notFound;
    },
    [api, mapUuid, selectedVersionId, geoObjects, runBulk, updateMerged],
  );

  const error =
    versionsError ??
    geoObjectsError ??
    geoObjectGroupsError ??
    layersError ??
    (layerDataError ? errorMessage(layerDataError) : null);

  const value = useMemo<MapData>(
    () => ({
      uuid,
      map,
      loading: mapsLoading,
      versions,
      selectedVersion,
      setSelectedVersion,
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
      geoObjectGroupColors,
      suggestGeoObjectGroupColor,
      saveGeoObjectGroup,
      setGeoObjectGroupColor: setGeoObjectGroupColorAction,
      deleteGeoObjectGroup,
      layers,
      visibleLayers,
      toggleLayerVisible,
      layerColors,
      setLayerColor,
      suggestLayerColor,
      layerData,
      saveLayer,
      deleteLayer,
      layerDraft,
      editLayer,
      saveLayerDraft,
      reloadVersions,
      error,
    }),
    [
      uuid,
      map,
      mapsLoading,
      versions,
      selectedVersion,
      setSelectedVersion,
      geoObjects,
      geoObjectFilter,
      geoObjectGroupFilter,
      filteredGeoObjects,
      showGeoObjectsOnMap,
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
      geoObjectGroupColors,
      suggestGeoObjectGroupColor,
      saveGeoObjectGroup,
      setGeoObjectGroupColorAction,
      deleteGeoObjectGroup,
      layers,
      visibleLayers,
      toggleLayerVisible,
      layerColors,
      setLayerColor,
      suggestLayerColor,
      layerData,
      saveLayer,
      deleteLayer,
      layerDraft,
      editLayer,
      saveLayerDraft,
      reloadVersions,
      error,
    ],
  );

  return <MapContext.Provider value={value}>{children}</MapContext.Provider>;
}
