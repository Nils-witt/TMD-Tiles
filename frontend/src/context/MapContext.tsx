import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react';
import { useMaps } from '../features/maps/useMaps.ts';
import type { GeoObject, MapSummary, MapVersion } from '../api/types.ts';
import { useApi } from '../api/useApi.ts';

type MapsProviderProps = {
  children: ReactNode;
  uuid: string | null;
};

export function MapProvider({ children, uuid }: MapsProviderProps) {
  const { maps } = useMaps();

  const api = useApi();
  const [versions, setVersions] = useState<MapVersion[]>([]);
  const [_, setError] = useState<string | null>(null);

  const [geoObjects, setGeoObjects] = useState<GeoObject[]>([]);

  const [selectedVersion, setSelectedVersion] = useState<MapVersion | null>(null);
  const [selectedGeoObject, setSelectedGeoObject] = useState<string | null>(null);

  const map = useMemo(() => {
    if (!uuid) return undefined;
    return maps.find((m) => m.uuid === uuid);
  }, [maps, uuid]);

  const reloadGeoObjects = useCallback(async () => {
    if (!map || !selectedVersion) return;
    setError(null);
    try {
      setGeoObjects(await api.listGeoObjects(map.uuid, selectedVersion.version));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [api, map, selectedVersion]);

  const saveGeoObject = useCallback(
    (geoObject: Partial<GeoObject>) => {
      if (!map || !selectedVersion) return;
      if (!geoObject.uuid) {
        // Create new geo object
        api
          .createGeoObject(map.uuid, selectedVersion.version, geoObject)
          .then(() => reloadGeoObjects());
      } else {
        // Update existing geo object
        api
          .updateGeoObject(map.uuid, selectedVersion.version, geoObject.uuid, geoObject)
          .then(() => reloadGeoObjects());
      }
    },
    [api, map, selectedVersion, reloadGeoObjects],
  );

  useEffect(() => {
    reloadGeoObjects();
  }, [reloadGeoObjects]);

  const reloadVersions = useCallback(() => {
    if (!map) {
      setVersions([]);
      setSelectedVersion(null);
      return;
    }

    let cancelled = false;
    api
      .listMapVersions(map.uuid)
      .then((data) => {
        if (cancelled) return;
        setVersions(data);
        const currentVersion = data.find((v) => v.version === map.currentVersion);
        setSelectedVersion(currentVersion || null);
      })
      .catch(() => {
        if (!cancelled) {
          setVersions([]);
          setSelectedVersion(null);
        }
      });

    return () => {
      cancelled = true;
    };
  }, [map, api]);
  useEffect(() => {
    reloadVersions();
  }, [reloadVersions]);
  useEffect(() => {
    if (!map) {
      setSelectedVersion(null);
      setSelectedGeoObject(null);
    } else {
      const currentVersion = versions.find((v) => v.version === map.currentVersion);
      setSelectedVersion(currentVersion || null);
      setSelectedGeoObject(null);
    }
  }, [map, versions]);

  const value = useMemo(() => {
    return {
      uuid,
      map,
      versions,
      selectedVersion,
      setSelectedVersion,
      geoObjects,
      selectedGeoObject,
      setSelectedGeoObject,
      saveGeoObject,
      reloadVersions,
    };
  }, [map, uuid, versions, selectedVersion, geoObjects, selectedGeoObject, saveGeoObject]);

  return <MapContext.Provider value={value}>{children}</MapContext.Provider>;
}

export interface MapData {
  uuid: string | null;
  map?: MapSummary;
  versions: MapVersion[];
  selectedVersion: MapVersion | null;
  setSelectedVersion: (version: MapVersion | null) => void;
  geoObjects: GeoObject[];
  selectedGeoObject: string | null;
  setSelectedGeoObject: (geoObjectId: string | null) => void;
  saveGeoObject: (geoObject: Partial<GeoObject>) => void;
  reloadVersions: () => void;
}

export const MapContext = createContext<MapData | null>(null);

export function useMap(): MapData {
  const ctx = useContext(MapContext);
  if (!ctx) throw new Error('useMap must be used within MapProvider');
  return ctx;
}
