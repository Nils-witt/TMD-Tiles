import { type ReactNode, useCallback, useMemo, useState } from 'react';
import { useMaps } from '../hooks/useMaps.ts';
import type { GeoObject, MapVersion } from '../api/types.ts';
import { useApi } from '../hooks/useApi.ts';
import { queryKeys } from '../api/queryKeys.ts';
import { useApiQuery } from '../hooks/useApiQuery.ts';
import { MapContext, type MapData } from './MapContext.ts';
import type { GeoObjectImportItem } from '../features/maps/geoObjectsCsv.ts';

type MapsProviderProps = {
  children: ReactNode;
  uuid: string | null;
};

const NO_VERSIONS: MapVersion[] = [];
const NO_GEO_OBJECTS: GeoObject[] = [];
const NO_SELECTION: string[] = [];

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
  const filteredGeoObjects = useMemo(() => {
    const term = geoObjectFilter.toLowerCase();
    return geoObjects.filter((o) => o.name.toLowerCase().includes(term));
  }, [geoObjects, geoObjectFilter]);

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
      onSettled?.(items.filter((_, i) => results[i].status === 'fulfilled'));
      await reloadGeoObjects();
      const failed = results.filter((r): r is PromiseRejectedResult => r.status === 'rejected');
      if (failed.length > 0) {
        const reason = failed[0].reason;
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

  const error = versionsError ?? geoObjectsError;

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
      filteredGeoObjects,
      showGeoObjectsOnMap,
      selectedGeoObjects,
      setSelectedGeoObjects,
      toggleSelectedGeoObject,
      saveGeoObject,
      deleteGeoObjects,
      patchGeoObjects,
      importGeoObjects,
      reloadVersions,
      error,
    ],
  );

  return <MapContext.Provider value={value}>{children}</MapContext.Provider>;
}
