import { useEffect } from 'react';
import { useApi } from './useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from './useApiQuery';
import type { VersionInfo } from '../api/types';

const NO_VERSION: VersionInfo = { commit: '' };

/** useInstanceName returns the operator-configured instance name from the
 * public GET /version ('' when unset) and keeps the browser tab title in sync
 * with it, falling back to "TileServe". */
export function useInstanceName(): string {
  const api = useApi();
  const { data } = useApiQuery(
    { queryKey: queryKeys.version, queryFn: () => api.getVersion() },
    NO_VERSION,
  );
  const instanceName = data.instanceName ?? '';

  useEffect(() => {
    document.title = 'TileServe on ' + (instanceName || document.location.host);
  }, [instanceName]);

  return instanceName;
}
