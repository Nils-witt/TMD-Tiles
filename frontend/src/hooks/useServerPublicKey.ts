import { useMemo } from 'react';
import { useApi } from './useApi';
import { queryKeys } from '../api/queryKeys';
import { useApiQuery } from './useApiQuery';
import type { VersionInfo } from '../api/types';

export interface ServerPublicKeyData {
  publicKeyPem: string;
  /** This server's own persistent identifier (see GET /version) — an admin
   * registers this server's public key on a remote under this id, since
   * that's the value this server signs its outbound sync JWTs' `kid` with. */
  serverUuid: string;
  error: string | null;
}

const NO_KEY = { publicKeyPem: '' };
const NO_VERSION: VersionInfo = { commit: '' };

export function useServerPublicKey(): ServerPublicKeyData {
  const api = useApi();
  const { data: keyData, error: keyError } = useApiQuery(
    { queryKey: queryKeys.serverPublicKey, queryFn: () => api.getServerPublicKey() },
    NO_KEY,
  );
  const { data: versionData, error: versionError } = useApiQuery(
    { queryKey: queryKeys.version, queryFn: () => api.getVersion() },
    NO_VERSION,
  );
  return useMemo(
    () => ({
      publicKeyPem: keyData.publicKeyPem,
      serverUuid: versionData.serverUuid ?? '',
      error: keyError ?? versionError,
    }),
    [keyData, versionData, keyError, versionError],
  );
}
