import { createContext, useContext } from 'react';
import type { AuditLogEntry } from '../../api/types';

export interface AuditLogData {
  entries: AuditLogEntry[];
  hasMore: boolean;
  error: string | null;
  load: (filter: AuditLogFilter, reset: boolean) => Promise<void>;
}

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

export const AuditLogContext = createContext<AuditLogData | null>(null);

export function useAuditLog(): AuditLogData {
  const ctx = useContext(AuditLogContext);
  if (!ctx) throw new Error('useAuditLog must be used within AuditLogProvider');
  return ctx;
}
