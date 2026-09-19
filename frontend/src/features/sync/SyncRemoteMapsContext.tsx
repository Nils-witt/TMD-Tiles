import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { RemoteMap, SyncRemote } from '../../api/types';
import { SyncRemoteMapsContext, type SyncRemoteMapsData } from './useSyncRemoteMaps';

export function SyncRemoteMapsProvider({
  remote,
  children,
}: {
  remote: SyncRemote | null;
  children: ReactNode;
}) {
  const api = useApi();
  const [remoteMaps, setRemoteMaps] = useState<RemoteMap[]>([]);
  const [selectedMapUuids, setSelectedMapUuids] = useState<string[]>([]);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!remote) return;
    let cancelled = false;
    Promise.all([api.listRemoteMaps(remote.id), api.listSelectedRemoteMaps(remote.id)])
      .then(([maps, selectedIds]) => {
        if (cancelled) return;
        setRemoteMaps(maps);
        setSelectedMapUuids(selectedIds);
        setError(null);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [api, remote]);

  const value = useMemo<SyncRemoteMapsData>(
    () => ({ remoteMaps, selectedMapUuids, error }),
    [remoteMaps, selectedMapUuids, error],
  );

  return <SyncRemoteMapsContext.Provider value={value}>{children}</SyncRemoteMapsContext.Provider>;
}
