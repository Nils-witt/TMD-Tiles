import { useCallback, useMemo } from 'react';
import { useInfiniteQuery } from '@tanstack/react-query';
import { useApi } from '../../api/useApi';
import { queryKeys } from '../../api/queryKeys';
import type { AuditLogEntry } from '../../api/types';
import { errorMessage } from '../../lib/errors';

const PAGE_SIZE = 100;

export interface AuditLogFilter {
  actor: string;
  action: string;
  entityType: string;
  entityId: string;
}

export const emptyAuditLogFilter: AuditLogFilter = {
  actor: '',
  action: '',
  entityType: '',
  entityId: '',
};

export interface AuditLogData {
  entries: AuditLogEntry[];
  hasMore: boolean;
  loadingMore: boolean;
  error: string | null;
  loadMore: () => void;
  /** Refetches everything loaded so far. */
  reload: () => void;
}

const NO_ENTRIES: AuditLogEntry[] = [];

/** The audit log for `filter`, newest first, fetched a page at a time. Each
 * distinct filter is its own cached list, so "load more" always continues the
 * filter that is on screen. */
export function useAuditLog(filter: AuditLogFilter): AuditLogData {
  const api = useApi();
  const { data, error, hasNextPage, isFetchingNextPage, fetchNextPage, refetch } = useInfiniteQuery(
    {
      queryKey: queryKeys.auditLogs(filter),
      queryFn: ({ pageParam }) =>
        api.listAuditLogs({ ...filter, limit: PAGE_SIZE, offset: pageParam }),
      initialPageParam: 0,
      getNextPageParam: (lastPage, allPages) =>
        lastPage.length === PAGE_SIZE ? allPages.reduce((n, p) => n + p.length, 0) : undefined,
      // An audit trail should be current whenever it is opened.
      staleTime: 0,
    },
  );

  const entries = useMemo(() => data?.pages.flat() ?? NO_ENTRIES, [data]);
  const loadMore = useCallback(() => {
    if (!isFetchingNextPage) void fetchNextPage();
  }, [isFetchingNextPage, fetchNextPage]);
  const reload = useCallback(() => void refetch(), [refetch]);

  return {
    entries,
    hasMore: hasNextPage,
    loadingMore: isFetchingNextPage,
    error: error ? errorMessage(error) : null,
    loadMore,
    reload,
  };
}
