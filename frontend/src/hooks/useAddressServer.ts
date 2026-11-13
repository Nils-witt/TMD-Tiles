import { useEffect, useState } from 'react';
import { queryKeys } from '../api/queryKeys';
import type { Address, MapDetail, VersionInfo } from '../api/types';
import { useApi } from './useApi';
import { useApiQuery } from './useApiQuery';

const NO_VERSION: VersionInfo = { commit: '' };
const NO_ADDRESSES: Address[] = [];

/** Characters needed before addresses are searched; fewer would match nearly
 * every street. */
export const MIN_ADDRESS_SEARCH = 2;

/** How long typing has to pause before a search is sent. */
const SEARCH_DEBOUNCE_MS = 250;

/** Whether the server has an address server configured (GET /version). */
export function useAddressServerAvailable(): boolean {
  const api = useApi();
  const { data } = useApiQuery(
    { queryKey: queryKeys.version, queryFn: () => api.getVersion() },
    NO_VERSION,
  );
  return data.addressServerAvailable ?? false;
}

function useDebounced<T>(value: T, delayMs: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delayMs);
    return () => clearTimeout(timer);
  }, [value, delayMs]);
  return debounced;
}

/** Address server matches for the typed `input`, searched once typing pauses
 * and only while `enabled`. */
export function useAddressSearch(
  input: string,
  enabled: boolean,
): { addresses: Address[]; loading: boolean } {
  const api = useApi();
  const q = useDebounced(input.trim(), SEARCH_DEBOUNCE_MS);
  const searching = enabled && q.length >= MIN_ADDRESS_SEARCH;
  const { data, loading } = useApiQuery(
    {
      queryKey: queryKeys.addressSearch(q),
      queryFn: () => api.searchAddresses(q),
      enabled: searching,
    },
    NO_ADDRESSES,
  );
  return { addresses: searching ? data : NO_ADDRESSES, loading };
}

/** The map with its last address sync outcome, refreshed by realtime notices. */
export function useMapDetail(mapUuid: string, enabled: boolean): MapDetail | null {
  const api = useApi();
  const { data } = useApiQuery<MapDetail | null>(
    { queryKey: queryKeys.mapDetail(mapUuid), queryFn: () => api.getMap(mapUuid), enabled },
    null,
  );
  return data;
}
