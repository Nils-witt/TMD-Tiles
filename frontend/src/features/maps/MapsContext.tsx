import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { MapSummary } from '../../api/types';
import { MapsContext, type MapsData } from './useMaps';

export function MapsProvider({ children }: { children: ReactNode }) {
  const api = useApi();
  const [maps, setMaps] = useState<MapSummary[]>([]);

  const reloadMaps = useCallback(async () => {
    setMaps(await api.listMaps());
  }, [api]);

  useEffect(() => {
    let cancelled = false;
    api
      .listMaps()
      .then((list) => {
        if (!cancelled) setMaps(list);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [api]);

  const mapsByUuid = useMemo(() => new Map(maps.map((m) => [m.uuid, m])), [maps]);
  const mapName = useCallback((uuid: string) => mapsByUuid.get(uuid)?.name ?? uuid, [mapsByUuid]);

  const value = useMemo<MapsData>(
    () => ({ maps, reloadMaps, mapName }),
    [maps, reloadMaps, mapName],
  );

  return <MapsContext.Provider value={value}>{children}</MapsContext.Provider>;
}
