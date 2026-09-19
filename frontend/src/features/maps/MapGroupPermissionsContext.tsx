import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { MapGroupPermission, MapSummary } from '../../api/types';
import { MapGroupPermissionsContext, type MapGroupPermissionsData } from './useMapGroupPermissions';

export function MapGroupPermissionsProvider({
  map,
  children,
}: {
  map: MapSummary;
  children: ReactNode;
}) {
  const api = useApi();
  const [groupGrants, setGroupGrants] = useState<MapGroupPermission[]>([]);
  const [error, setError] = useState<string | null>(null);

  const reloadGroupPermissions = useCallback(async () => {
    setError(null);
    try {
      setGroupGrants(await api.listMapGroupPermissions(map.uuid));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [api, map]);

  useEffect(() => {
    let cancelled = false;
    api
      .listMapGroupPermissions(map.uuid)
      .then((data) => {
        if (cancelled) return;
        setGroupGrants(data);
        setError(null);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [api, map]);

  const value = useMemo<MapGroupPermissionsData>(
    () => ({ groupGrants, error, reloadGroupPermissions }),
    [groupGrants, error, reloadGroupPermissions],
  );

  return (
    <MapGroupPermissionsContext.Provider value={value}>
      {children}
    </MapGroupPermissionsContext.Provider>
  );
}
