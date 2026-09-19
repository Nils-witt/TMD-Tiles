import { createContext, useContext } from 'react';
import type { ApiKeyScope } from '../../api/types';

export interface ApiKeyScopesData {
  scopes: ApiKeyScope[];
  error: string | null;
  reloadScopes: () => Promise<void>;
}

export const ApiKeyScopesContext = createContext<ApiKeyScopesData | null>(null);

export function useApiKeyScopes(): ApiKeyScopesData {
  const ctx = useContext(ApiKeyScopesContext);
  if (!ctx) throw new Error('useApiKeyScopes must be used within ApiKeyScopesProvider');
  return ctx;
}
