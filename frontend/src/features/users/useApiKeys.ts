import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';
import type { ApiKey } from '../../api/types';

export interface ApiKeysData {
  keys: ApiKey[];
  error: string | null;
  reloadKeys: () => Promise<void>;
}

const NO_KEYS: ApiKey[] = [];

/** The API keys of `username`; nothing is loaded while it is null (modal closed). */
export function useApiKeys(username: string | null): ApiKeysData {
  const api = useApi();
  const {
    data: keys,
    error,
    reload: reloadKeys,
  } = useApiQuery(
    {
      queryKey: queryKeys.apiKeys(username ?? ''),
      queryFn: () => api.listApiKeys(username!),
      enabled: !!username,
      fresh: true,
    },
    NO_KEYS,
  );
  return useMemo(() => ({ keys, error, reloadKeys }), [keys, error, reloadKeys]);
}
