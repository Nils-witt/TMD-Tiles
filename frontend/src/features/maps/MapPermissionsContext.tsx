import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { MapPermission, MapSummary } from '../../api/types';
import { MapPermissionsContext, type MapPermissionsData } from './useMapPermissions';

export function MapPermissionsProvider({
  map,
  children,
}: {
  map: MapSummary;
  children: ReactNode;
}) {
  const api = useApi();
  const [grants, setGrants] = useState<MapPermission[]>([]);
  const [error, setError] = useState<string | null>(null);

  const reloadPermissions = useCallback(async () => {
    setError(null);
    try {
      setGrants(await api.listMapPermissions(map.uuid));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [api, map]);

  useEffect(() => {
    let cancelled = false;
    api
      .listMapPermissions(map.uuid)
      .then((data) => {
        if (cancelled) return;
        setGrants(data);
        setError(null);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [api, map]);

  const value = useMemo<MapPermissionsData>(
    () => ({ grants, error, reloadPermissions }),
    [grants, error, reloadPermissions],
  );

  return <MapPermissionsContext.Provider value={value}>{children}</MapPermissionsContext.Provider>;
}
