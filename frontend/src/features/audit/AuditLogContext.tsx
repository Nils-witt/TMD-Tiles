import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useApi } from '../../api/useApi';
import type { AuditLogEntry } from '../../api/types';
import {
  AuditLogContext,
  emptyAuditLogFilter,
  type AuditLogData,
  type AuditLogFilter,
} from './useAuditLog';

const PAGE_SIZE = 100;

export function AuditLogProvider({ children }: { children: ReactNode }) {
  const api = useApi();
  const [entries, setEntries] = useState<AuditLogEntry[]>([]);
  const [hasMore, setHasMore] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const offsetRef = useRef(0);

  const load = useCallback(
    async (f: AuditLogFilter, reset: boolean) => {
      setError(null);
      const nextOffset = reset ? 0 : offsetRef.current;
      try {
        const page = await api.listAuditLogs({ ...f, limit: PAGE_SIZE, offset: nextOffset });
        setEntries((prev) => (reset ? page : [...prev, ...page]));
        offsetRef.current = nextOffset + page.length;
        setHasMore(page.length === PAGE_SIZE);
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      }
    },
    [api],
  );

  // Initial load; subsequent loads are user-triggered.
  useEffect(() => {
    let cancelled = false;
    api
      .listAuditLogs({ ...emptyAuditLogFilter, limit: PAGE_SIZE, offset: 0 })
      .then((page) => {
        if (cancelled) return;
        setEntries(page);
        offsetRef.current = page.length;
        setHasMore(page.length === PAGE_SIZE);
        setError(null);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [api]);

  const value = useMemo<AuditLogData>(
    () => ({ entries, hasMore, error, load }),
    [entries, hasMore, error, load],
  );

  return <AuditLogContext.Provider value={value}>{children}</AuditLogContext.Provider>;
}
