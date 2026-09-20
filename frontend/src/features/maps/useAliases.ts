import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';
import type { MapAlias } from '../../api/types';

export interface AliasesData {
  aliases: MapAlias[];
  error: string | null;
  reloadAliases: () => Promise<void>;
}

const NO_ALIASES: MapAlias[] = [];

export function useAliases(mapUuid: string): AliasesData {
  const api = useApi();
  const {
    data: aliases,
    error,
    reload: reloadAliases,
  } = useApiQuery(
    {
      queryKey: queryKeys.mapAliases(mapUuid),
      queryFn: () => api.listMapAliases(mapUuid),
      fresh: true,
    },
    NO_ALIASES,
  );
  return useMemo(() => ({ aliases, error, reloadAliases }), [aliases, error, reloadAliases]);
}
