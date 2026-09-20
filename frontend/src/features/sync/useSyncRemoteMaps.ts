import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';
import type { RemoteMap } from '../../api/types';

export interface SyncRemoteMapsData {
  remoteMaps: RemoteMap[];
  selectedMapUuids: string[];
  error: string | null;
}

const NOTHING = { remoteMaps: [] as RemoteMap[], selectedMapUuids: [] as string[] };

/** The maps a sync remote offers and which of them are selected; nothing is
 * loaded while `remoteId` is null (modal closed). The two arrays keep their
 * identity across refetches that return the same data, which the picker
 * relies on to not reset the user's unsaved choices. */
export function useSyncRemoteMaps(remoteId: string | null): SyncRemoteMapsData {
  const api = useApi();
  const { data, error } = useApiQuery(
    {
      queryKey: queryKeys.syncRemoteMaps(remoteId ?? ''),
      queryFn: async () => {
        const [remoteMaps, selectedMapUuids] = await Promise.all([
          api.listRemoteMaps(remoteId!),
          api.listSelectedRemoteMaps(remoteId!),
        ]);
        return { remoteMaps, selectedMapUuids };
      },
      enabled: !!remoteId,
      fresh: true,
    },
    NOTHING,
  );
  return useMemo(
    () => ({ remoteMaps: data.remoteMaps, selectedMapUuids: data.selectedMapUuids, error }),
    [data, error],
  );
}
