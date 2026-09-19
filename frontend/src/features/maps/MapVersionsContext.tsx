import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { MapSummary, MapVersion } from '../../api/types';
import { MapVersionsContext, type MapVersionsData } from './useMapVersions';

export function MapVersionsProvider({
  map,
  children,
}: {
  map: MapSummary | null;
  children: ReactNode;
}) {
  const api = useApi();
  const [versions, setVersions] = useState<MapVersion[]>([]);
  const [error, setError] = useState<string | null>(null);

  const reloadVersions = useCallback(async () => {
    if (!map) return;
    setError(null);
    try {
      setVersions(await api.listMapVersions(map.uuid));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [api, map]);

  useEffect(() => {
    if (!map) return;
    let cancelled = false;
    api
      .listMapVersions(map.uuid)
      .then((data) => {
        if (cancelled) return;
        setVersions(data);
        setError(null);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [api, map]);

  const value = useMemo<MapVersionsData>(
    () => ({ versions, error, reloadVersions }),
    [versions, error, reloadVersions],
  );

  return <MapVersionsContext.Provider value={value}>{children}</MapVersionsContext.Provider>;
}
