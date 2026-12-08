import { useMemo, useState } from 'react';
import { Button, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import ErrorBanner from '../../../components/ErrorBanner';
import { useConfirm } from '../../../hooks/useConfirm';
import GrantDialog, { type GrantSubject } from './GrantDialog';
import GrantRow from './GrantRow';
import type { GrantFormState } from './grantForm';
import './GrantList.scss';
import SymbolIcon from '@/components/symbols/SymbolIcon';

/** A map's grants of one kind (to users, or to groups): the existing ones as a
 * list, and one dialog for adding a grant and for changing one. */
export default function GrantList({
  title,
  subjectLabel,
  entries,
  candidates,
  error,
  emptyText,
  onSave,
  onRevoke,
}: {
  title: string;
  /** "User" or "Group". */
  subjectLabel: string;
  entries: readonly { subject: GrantSubject; grant: GrantFormState }[];
  /** Everyone a grant could be made for, including those that already have one. */
  candidates: readonly GrantSubject[];
  error: string | null;
  emptyText: string;
  /** Creates or replaces the subject's grant; rejects with the error to show in the dialog. */
  onSave: (subjectId: string, grant: GrantFormState) => Promise<void>;
  /** Revokes the subject's grant; shows its own errors. */
  onRevoke: (subjectId: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  const confirm = useConfirm();
  // The subject stays after the dialog closes so it doesn't flip to "add"
  // while it fades out.
  const [dialog, setDialog] = useState<{ open: boolean; subjectId: string | null }>({
    open: false,
    subjectId: null,
  });

  const editing = entries.find((e) => e.subject.id === dialog.subjectId) ?? null;
  const unGranted = useMemo(() => {
    const granted = new Set(entries.map((e) => e.subject.id));
    return candidates.filter((c) => !granted.has(c.id));
  }, [entries, candidates]);

  const revoke = async (subject: GrantSubject) => {
    const ok = await confirm({
      title: t('permissionsPanel.revokeTitle'),
      message: t('permissionsPanel.revokeMessage', { name: subject.name }),
      confirmLabel: t('permissionsPanel.revoke'),
      destructive: true,
    });
    if (ok) await onRevoke(subject.id);
  };

  return (
    <section className="grant-list-section">
      <div className="grant-list-section__header">
        <Typography variant="subtitle2" component="h4">
          {title}
        </Typography>
        <Button
          size="small"
          variant="contained"
          startIcon={<SymbolIcon name="add" />}
          disabled={unGranted.length === 0}
          onClick={() => setDialog({ open: true, subjectId: null })}
        >
          {t('common.add')}
        </Button>
      </div>
      <ErrorBanner message={error} />
      <ul className="grant-list">
        {entries.map(({ subject, grant }) => (
          <GrantRow
            key={subject.id}
            name={subject.name}
            grant={grant}
            onEdit={() => setDialog({ open: true, subjectId: subject.id })}
            onRevoke={() => void revoke(subject)}
          />
        ))}
      </ul>
      {entries.length === 0 && (
        <Typography variant="body2" color="text.secondary" className="grant-list-section__empty">
          {emptyText}
        </Typography>
      )}
      <GrantDialog
        open={dialog.open}
        title={
          editing
            ? t('permissionsPanel.editSubject', { name: editing.subject.name })
            : t('permissionsPanel.addSubject', { subject: subjectLabel })
        }
        subjectLabel={subjectLabel}
        candidates={unGranted}
        initial={editing}
        onClose={() => setDialog((d) => ({ ...d, open: false }))}
        onSubmit={onSave}
      />
    </section>
  );
}
