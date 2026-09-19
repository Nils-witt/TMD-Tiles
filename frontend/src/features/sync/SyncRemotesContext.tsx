import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { SyncRemote } from '../../api/types';
import { SyncRemotesContext, type SyncRemotesData } from './useSyncRemotes';

export function SyncRemotesProvider({ children }: { children: ReactNode }) {
  const api = useApi();
  const [remotes, setRemotes] = useState<SyncRemote[]>([]);
  const [error, setError] = useState<string | null>(null);

  const reloadRemotes = useCallback(async () => {
    setError(null);
    try {
      setRemotes(await api.listSyncRemotes());
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [api]);

  useEffect(() => {
    let cancelled = false;
    api
      .listSyncRemotes()
      .then((data) => {
        if (cancelled) return;
        setRemotes(data);
        setError(null);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [api]);

  const value = useMemo<SyncRemotesData>(
    () => ({ remotes, error, reloadRemotes }),
    [remotes, error, reloadRemotes],
  );

  return <SyncRemotesContext.Provider value={value}>{children}</SyncRemotesContext.Provider>;
}
