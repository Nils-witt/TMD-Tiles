import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { ApiKey, ApiKeyScope } from '../../api/types';
import { ApiKeyScopesContext, type ApiKeyScopesData } from './useApiKeyScopes';

export function ApiKeyScopesProvider({
  username,
  apiKey,
  children,
}: {
  username: string | null;
  apiKey: ApiKey | null;
  children: ReactNode;
}) {
  const api = useApi();
  const [scopes, setScopes] = useState<ApiKeyScope[]>([]);
  const [error, setError] = useState<string | null>(null);

  const reloadScopes = useCallback(async () => {
    if (!username || !apiKey) return;
    setError(null);
    try {
      setScopes(await api.listApiKeyScopes(username, apiKey.id));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [api, username, apiKey]);

  useEffect(() => {
    if (!username || !apiKey) return;
    let cancelled = false;
    api
      .listApiKeyScopes(username, apiKey.id)
      .then((data) => {
        if (cancelled) return;
        setScopes(data);
        setError(null);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [api, username, apiKey]);

  const value = useMemo<ApiKeyScopesData>(
    () => ({ scopes, error, reloadScopes }),
    [scopes, error, reloadScopes],
  );

  return <ApiKeyScopesContext.Provider value={value}>{children}</ApiKeyScopesContext.Provider>;
}
