import { useState, type FormEvent } from 'react';
import { Box, Button, Paper, Typography } from '@mui/material';
import ErrorBanner from '../../../components/ErrorBanner';
import { emptyAuditLogFilter, useAuditLog, type AuditLogFilter } from '../useAuditLog';
import AuditFilterForm from './AuditFilterForm';
import AuditEntriesTable from './AuditEntriesTable';
import './AuditTabContent.scss';

export default function AuditTabContent() {
  const { entries, hasMore, error, load } = useAuditLog();
  const [filter, setFilter] = useState<AuditLogFilter>(emptyAuditLogFilter);

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    load(filter, true);
  };

  const handleClear = () => {
    setFilter(emptyAuditLogFilter);
    load(emptyAuditLogFilter, true);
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
          {hasMore && <Button onClick={() => load(filter, false)}>Load more</Button>}
        </Box>
        <Typography variant="body2" color="text.secondary" className="audit-tab-content__note">
          Records every mutating admin/API action: users, maps, map permissions and aliases, version
          uploads, geo objects, API keys, and sync remotes. Most recent first.
        </Typography>
      </Paper>
    </Box>
  );
}
