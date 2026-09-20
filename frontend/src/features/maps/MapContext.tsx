import { type ReactNode, useCallback, useMemo, useState } from 'react';
import { useMaps } from './useMaps.ts';
import type { GeoObject, MapVersion } from '../../api/types.ts';
import { useApi } from '../../api/useApi.ts';
import { queryKeys } from '../../api/queryKeys.ts';
import { useApiQuery } from '../../api/useApiQuery.ts';
import { MapContext, type MapData } from './useMap.ts';

type MapsProviderProps = {
  children: ReactNode;
  uuid: string | null;
};

const NO_VERSIONS: MapVersion[] = [];
const NO_GEO_OBJECTS: GeoObject[] = [];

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

  const geoKey = mapUuid && selectedVersionId ? `${mapUuid}/${selectedVersionId}` : null;
  const [geoSelection, setGeoSelection] = useState<{ key: string; uuid: string } | null>(null);
  const selectedGeoObject = geoSelection?.key === geoKey ? geoSelection.uuid : null;
  const setSelectedGeoObject = useCallback(
    (geoObjectId: string | null) =>
      setGeoSelection(geoKey && geoObjectId ? { key: geoKey, uuid: geoObjectId } : null),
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

  const deleteGeoObjects = useCallback(
    async (geoObjectIds: string[]) => {
      if (!mapUuid || !selectedVersionId) throw new Error('No map version selected');
      const results = await Promise.allSettled(
        geoObjectIds.map((id) => api.deleteGeoObject(mapUuid, selectedVersionId, id)),
      );
      setGeoSelection((sel) =>
        sel &&
        geoObjectIds.includes(sel.uuid) &&
        results[geoObjectIds.indexOf(sel.uuid)].status === 'fulfilled'
          ? null
          : sel,
      );
      // Reload even after partial failure, so the list shows what is really left.
      await reloadGeoObjects();
      const failed = results.filter((r): r is PromiseRejectedResult => r.status === 'rejected');
      if (failed.length > 0) {
        const reason = failed[0].reason;
        const detail = reason instanceof Error ? reason.message : String(reason);
        throw new Error(
          geoObjectIds.length === 1
            ? detail
            : `${failed.length} of ${geoObjectIds.length} deletions failed: ${detail}`,
        );
      }
    },
    [api, mapUuid, selectedVersionId, reloadGeoObjects],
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
      selectedGeoObject,
      setSelectedGeoObject,
      saveGeoObject,
      deleteGeoObjects,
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
      selectedGeoObject,
      setSelectedGeoObject,
      saveGeoObject,
      deleteGeoObjects,
      reloadVersions,
      error,
    ],
  );

  return <MapContext.Provider value={value}>{children}</MapContext.Provider>;
}
