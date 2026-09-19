import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { MapAlias, MapSummary } from '../../api/types';
import { AliasesContext, type AliasesData } from './useAliases';

export function AliasesProvider({ map, children }: { map: MapSummary; children: ReactNode }) {
  const api = useApi();
  const [aliases, setAliases] = useState<MapAlias[]>([]);
  const [error, setError] = useState<string | null>(null);

  const reloadAliases = useCallback(async () => {
    setError(null);
    try {
      setAliases(await api.listMapAliases(map.uuid));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [api, map]);

  useEffect(() => {
    let cancelled = false;
    api
      .listMapAliases(map.uuid)
      .then((data) => {
        if (cancelled) return;
        setAliases(data);
        setError(null);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [api, map]);

  const value = useMemo<AliasesData>(
    () => ({ aliases, error, reloadAliases }),
    [aliases, error, reloadAliases],
  );

  return <AliasesContext.Provider value={value}>{children}</AliasesContext.Provider>;
}
