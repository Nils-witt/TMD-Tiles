import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import { ServerPublicKeyContext, type ServerPublicKeyData } from './useServerPublicKey';

export function ServerPublicKeyProvider({ children }: { children: ReactNode }) {
  const api = useApi();
  const [publicKeyPem, setPublicKeyPem] = useState('');
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .getServerPublicKey()
      .then((data) => setPublicKeyPem(data.publicKeyPem))
      .catch((err) => setError(err instanceof Error ? err.message : String(err)));
  }, [api]);

  const value = useMemo<ServerPublicKeyData>(
    () => ({ publicKeyPem, error }),
    [publicKeyPem, error],
  );

  return (
    <ServerPublicKeyContext.Provider value={value}>{children}</ServerPublicKeyContext.Provider>
  );
}
