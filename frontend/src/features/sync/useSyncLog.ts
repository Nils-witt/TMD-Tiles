import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';
import type { SyncLogEntry } from '../../api/types';

export interface SyncLogData {
  entries: SyncLogEntry[];
  error: string | null;
  reloadLog: () => Promise<void>;
}

const NO_ENTRIES: SyncLogEntry[] = [];

/** The activity log of a sync remote; nothing is loaded while `remoteId` is null (modal closed). */
export function useSyncLog(remoteId: string | null): SyncLogData {
  const api = useApi();
  const {
    data: entries,
    error,
    reload: reloadLog,
  } = useApiQuery(
    {
      queryKey: queryKeys.syncLog(remoteId ?? ''),
      queryFn: () => api.listSyncRemoteLogs(remoteId!),
      enabled: !!remoteId,
      fresh: true,
    },
    NO_ENTRIES,
  );
  return useMemo(() => ({ entries, error, reloadLog }), [entries, error, reloadLog]);
}
