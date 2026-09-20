import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';
import type { MapSummary } from '../../api/types';

export interface MapsData {
  maps: MapSummary[];
  /** True until the list has loaded for the first time. */
  loading: boolean;
  error: string | null;
  reloadMaps: () => Promise<void>;
  mapName: (uuid: string) => string;
}

const NO_MAPS: MapSummary[] = [];

export function useMaps(): MapsData {
  const api = useApi();
  const {
    data: maps,
    loading,
    error,
    reload: reloadMaps,
  } = useApiQuery({ queryKey: queryKeys.maps, queryFn: () => api.listMaps() }, NO_MAPS);

  const mapName = useMemo(() => {
    const byUuid = new Map(maps.map((m) => [m.uuid, m]));
    return (uuid: string) => byUuid.get(uuid)?.name ?? uuid;
  }, [maps]);

  return useMemo(
    () => ({ maps, loading, error, reloadMaps, mapName }),
    [maps, loading, error, reloadMaps, mapName],
  );
}
