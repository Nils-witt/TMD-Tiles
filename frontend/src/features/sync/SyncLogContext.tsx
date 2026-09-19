import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { SyncLogEntry, SyncRemote } from '../../api/types';
import { SyncLogContext, type SyncLogData } from './useSyncLog';

export function SyncLogProvider({
  remote,
  children,
}: {
  remote: SyncRemote | null;
  children: ReactNode;
}) {
  const api = useApi();
  const [entries, setEntries] = useState<SyncLogEntry[]>([]);
  const [error, setError] = useState<string | null>(null);

  const reloadLog = useCallback(async () => {
    if (!remote) return;
    setError(null);
    try {
      setEntries(await api.listSyncRemoteLogs(remote.id));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [api, remote]);

  useEffect(() => {
    if (!remote) return;
    let cancelled = false;
    api
      .listSyncRemoteLogs(remote.id)
      .then((data) => {
        if (cancelled) return;
        setEntries(data);
        setError(null);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [api, remote]);

  const value = useMemo<SyncLogData>(
    () => ({ entries, error, reloadLog }),
    [entries, error, reloadLog],
  );

  return <SyncLogContext.Provider value={value}>{children}</SyncLogContext.Provider>;
}
