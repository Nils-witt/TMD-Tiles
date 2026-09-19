import { createContext, useContext } from 'react';
import type { MapAlias } from '../../api/types';

export interface AliasesData {
  aliases: MapAlias[];
  error: string | null;
  reloadAliases: () => Promise<void>;
}

export const AliasesContext = createContext<AliasesData | null>(null);

export function useAliases(): AliasesData {
  const ctx = useContext(AliasesContext);
  if (!ctx) throw new Error('useAliases must be used within AliasesProvider');
  return ctx;
}
