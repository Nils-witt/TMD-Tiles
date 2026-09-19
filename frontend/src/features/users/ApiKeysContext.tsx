import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { ApiKey } from '../../api/types';
import { ApiKeysContext, type ApiKeysData } from './useApiKeys';

export function ApiKeysProvider({
  username,
  children,
}: {
  username: string | null;
  children: ReactNode;
}) {
  const api = useApi();
  const [keys, setKeys] = useState<ApiKey[]>([]);
  const [error, setError] = useState<string | null>(null);

  const reloadKeys = useCallback(async () => {
    if (!username) return;
    setError(null);
    try {
      setKeys(await api.listApiKeys(username));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [api, username]);

  useEffect(() => {
    if (!username) return;
    let cancelled = false;
    api
      .listApiKeys(username)
      .then((data) => {
        if (cancelled) return;
        setKeys(data);
        setError(null);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [api, username]);

  const value = useMemo<ApiKeysData>(
    () => ({ keys, error, reloadKeys }),
    [keys, error, reloadKeys],
  );

  return <ApiKeysContext.Provider value={value}>{children}</ApiKeysContext.Provider>;
}
