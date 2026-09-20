import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';
import type { ApiKeyScope } from '../../api/types';

export interface ApiKeyScopesData {
  scopes: ApiKeyScope[];
  error: string | null;
  reloadScopes: () => Promise<void>;
}

const NO_SCOPES: ApiKeyScope[] = [];

/** The scopes of one API key; nothing is loaded while either input is null (modal closed). */
export function useApiKeyScopes(username: string | null, keyId: string | null): ApiKeyScopesData {
  const api = useApi();
  const {
    data: scopes,
    error,
    reload: reloadScopes,
  } = useApiQuery(
    {
      queryKey: queryKeys.apiKeyScopes(username ?? '', keyId ?? ''),
      queryFn: () => api.listApiKeyScopes(username!, keyId!),
      enabled: !!username && !!keyId,
      fresh: true,
    },
    NO_SCOPES,
  );
  return useMemo(() => ({ scopes, error, reloadScopes }), [scopes, error, reloadScopes]);
}
