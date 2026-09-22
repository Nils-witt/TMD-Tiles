import type { FormEvent } from 'react';
import { Button, Paper, Stack, TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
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
  const { t } = useTranslation();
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
          label={t('auditEntriesTable.actor')}
          size="small"
          placeholder={t('auditFilterForm.actorPlaceholder')}
          value={filter.actor}
          onChange={(e) => onChange({ actor: e.target.value })}
        />
        <TextField
          label={t('auditEntriesTable.action')}
          size="small"
          placeholder={t('auditFilterForm.actionPlaceholder')}
          value={filter.action}
          onChange={(e) => onChange({ action: e.target.value })}
        />
        <TextField
          label={t('auditEntriesTable.entityType')}
          size="small"
          placeholder={t('auditFilterForm.entityTypePlaceholder')}
          value={filter.entityType}
          onChange={(e) => onChange({ entityType: e.target.value })}
        />
        <TextField
          label={t('auditEntriesTable.entityId')}
          size="small"
          value={filter.entityId}
          onChange={(e) => onChange({ entityId: e.target.value })}
        />
        <Button type="submit" variant="contained">
          {t('auditFilterForm.filter')}
        </Button>
        <Button type="button" onClick={onClear}>
          {t('common.clear')}
        </Button>
      </Stack>
    </Paper>
  );
}
