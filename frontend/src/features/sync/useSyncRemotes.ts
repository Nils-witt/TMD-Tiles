import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';
import type { SyncRemote } from '../../api/types';

export interface SyncRemotesData {
  remotes: SyncRemote[];
  error: string | null;
  reloadRemotes: () => Promise<void>;
}

const NO_REMOTES: SyncRemote[] = [];

export function useSyncRemotes(): SyncRemotesData {
  const api = useApi();
  const {
    data: remotes,
    error,
    reload: reloadRemotes,
  } = useApiQuery(
    { queryKey: queryKeys.syncRemotes, queryFn: () => api.listSyncRemotes() },
    NO_REMOTES,
  );
  return useMemo(() => ({ remotes, error, reloadRemotes }), [remotes, error, reloadRemotes]);
}
