import { createContext, useContext } from 'react';
import type { ApiKey } from '../../api/types';

export interface ApiKeysData {
  keys: ApiKey[];
  error: string | null;
  reloadKeys: () => Promise<void>;
}

export const ApiKeysContext = createContext<ApiKeysData | null>(null);

export function useApiKeys(): ApiKeysData {
  const ctx = useContext(ApiKeysContext);
  if (!ctx) throw new Error('useApiKeys must be used within ApiKeysProvider');
  return ctx;
}
