import type { FormEvent } from 'react';
import { Button, Paper, Stack, TextField } from '@mui/material';
import type { AuditLogFilter } from '../../hooks/useAuditLog';
import './AuditFilterForm.scss';

export default function AuditFilterForm({
  filter,
  onChange,
  onSubmit,
  onClear,
}: {
  filter: AuditLogFilter;
  onChange: (patch: Partial<AuditLogFilter>) => void;
  onSubmit: (e: FormEvent) => void;
  onClear: () => void;
}) {
  return (
    <Paper className="audit-filter-form">
      <Stack
        component="form"
        direction="row"
        spacing={2}
        useFlexGap
        className="audit-filter-form__form"
        onSubmit={onSubmit}
      >
        <TextField
          label="Actor"
          size="small"
          placeholder="username"
          value={filter.actor}
          onChange={(e) => onChange({ actor: e.target.value })}
        />
        <TextField
          label="Action"
          size="small"
          placeholder="e.g. create"
          value={filter.action}
          onChange={(e) => onChange({ action: e.target.value })}
        />
        <TextField
          label="Entity type"
          size="small"
          placeholder="e.g. map"
          value={filter.entityType}
          onChange={(e) => onChange({ entityType: e.target.value })}
        />
        <TextField
          label="Entity ID"
          size="small"
          value={filter.entityId}
          onChange={(e) => onChange({ entityId: e.target.value })}
        />
        <Button type="submit" variant="contained">
          Filter
        </Button>
        <Button type="button" onClick={onClear}>
          Clear
        </Button>
      </Stack>
    </Paper>
  );
}
