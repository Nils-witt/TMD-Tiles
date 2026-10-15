import { useMemo } from 'react';
import { useApi } from './useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from './useApiQuery';
import type { McpToken } from '../api/types';

export interface McpTokensData {
  tokens: McpToken[];
  error: string | null;
  loading: boolean;
  reloadTokens: () => Promise<void>;
}

const NO_TOKENS: McpToken[] = [];

/** The signed-in user's own active MCP tokens. */
export function useMcpTokens(): McpTokensData {
  const api = useApi();
  const {
    data: tokens,
    error,
    loading,
    reload: reloadTokens,
  } = useApiQuery({ queryKey: queryKeys.mcpTokens, queryFn: () => api.listMcpTokens() }, NO_TOKENS);
  return useMemo(
    () => ({ tokens, error, loading, reloadTokens }),
    [tokens, error, loading, reloadTokens],
  );
}
