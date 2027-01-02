import { useMemo } from 'react';
import { useApi } from './useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from './useApiQuery';
import type { ApiToken, TokenList } from '../api/types';

export interface ApiTokensData extends TokenList<ApiToken> {
  error: string | null;
  loading: boolean;
  reloadTokens: () => Promise<void>;
}

const NO_TOKENS: TokenList<ApiToken> = {
  tokens: [],
  maxLifetimeSeconds: null,
  loginRequired: false,
};

/** The signed-in user's own active API tokens. */
export function useApiTokens(): ApiTokensData {
  const api = useApi();
  const {
    data,
    error,
    loading,
    reload: reloadTokens,
  } = useApiQuery({ queryKey: queryKeys.apiTokens, queryFn: () => api.listApiTokens() }, NO_TOKENS);
  return useMemo(
    () => ({ ...data, error, loading, reloadTokens }),
    [data, error, loading, reloadTokens],
  );
}

/** The active API tokens of the service account `name` (admin group only);
 * nothing is loaded while it is null (modal closed). */
export function useServiceAccountTokens(name: string | null): ApiTokensData {
  const api = useApi();
  const {
    data,
    error,
    loading,
    reload: reloadTokens,
  } = useApiQuery(
    {
      queryKey: queryKeys.serviceAccountTokens(name ?? ''),
      queryFn: () => api.listServiceAccountTokens(name!),
      enabled: !!name,
      fresh: true,
    },
    NO_TOKENS,
  );
  return useMemo(
    () => ({ ...data, error, loading, reloadTokens }),
    [data, error, loading, reloadTokens],
  );
}
