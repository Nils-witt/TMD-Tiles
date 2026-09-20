import { useMemo } from 'react';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import { useApiQuery } from '../../api/useApiQuery';

export interface ServerPublicKeyData {
  publicKeyPem: string;
  error: string | null;
}

const NO_KEY = { publicKeyPem: '' };

export function useServerPublicKey(): ServerPublicKeyData {
  const api = useApi();
  const { data, error } = useApiQuery(
    { queryKey: queryKeys.serverPublicKey, queryFn: () => api.getServerPublicKey() },
    NO_KEY,
  );
  return useMemo(() => ({ publicKeyPem: data.publicKeyPem, error }), [data, error]);
}
