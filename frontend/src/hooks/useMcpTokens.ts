import { useMemo } from 'react';
import { useApi } from './useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from './useApiQuery';
import type { McpToken, TokenList } from '../api/types';

export interface McpTokensData extends TokenList<McpToken> {
  error: string | null;
  loading: boolean;
  reloadTokens: () => Promise<void>;
}

const NO_TOKENS: TokenList<McpToken> = {
  tokens: [],
  maxLifetimeSeconds: null,
  loginRequired: false,
};

/** The signed-in user's own active MCP tokens. */
export function useMcpTokens(): McpTokensData {
  const api = useApi();
  const {
    data,
    error,
    loading,
    reload: reloadTokens,
  } = useApiQuery({ queryKey: queryKeys.mcpTokens, queryFn: () => api.listMcpTokens() }, NO_TOKENS);
  return useMemo(
    () => ({ ...data, error, loading, reloadTokens }),
    [data, error, loading, reloadTokens],
  );
}
