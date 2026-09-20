import { useState, type FormEvent } from 'react';
import { Box, Button, Paper, Typography } from '@mui/material';
import ErrorBanner from '../../../components/ErrorBanner';
import { emptyAuditLogFilter, useAuditLog, type AuditLogFilter } from '../useAuditLog';
import AuditFilterForm from './AuditFilterForm';
import AuditEntriesTable from './AuditEntriesTable';
import './AuditTab.scss';

export default function AuditTab() {
  // `filter` is the form being edited; `applied` is what was last searched for
  // and what the list (and "load more") belongs to.
  const [filter, setFilter] = useState<AuditLogFilter>(emptyAuditLogFilter);
  const [applied, setApplied] = useState<AuditLogFilter>(emptyAuditLogFilter);
  const { entries, hasMore, loadingMore, error, loadMore, reload } = useAuditLog(applied);

  const search = (next: AuditLogFilter) => {
    // Searching for what is already shown means "refresh".
    if (JSON.stringify(next) === JSON.stringify(applied)) reload();
    else setApplied(next);
  };

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    search(filter);
  };

  const handleClear = () => {
    setFilter(emptyAuditLogFilter);
    search(emptyAuditLogFilter);
  };

  return (
    <Box>
      <AuditFilterForm
        filter={filter}
        onChange={(patch) => setFilter((f) => ({ ...f, ...patch }))}
        onSubmit={handleSubmit}
        onClear={handleClear}
      />

      <Paper className="audit-tab-content">
        <ErrorBanner message={error} />
        <AuditEntriesTable entries={entries} />
        <Box className="audit-tab-content__table">
          {hasMore && (
            <Button onClick={loadMore} disabled={loadingMore}>
              {loadingMore ? 'Loading…' : 'Load more'}
            </Button>
          )}
        </Box>
        <Typography variant="body2" color="text.secondary" className="audit-tab-content__note">
          Records every mutating admin/API action: users, maps, map permissions and aliases, version
          uploads, geo objects, API keys, and sync remotes. Most recent first.
        </Typography>
      </Paper>
    </Box>
  );
}
