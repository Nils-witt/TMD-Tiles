import { type FormEvent, useId, useState } from 'react';
import {
  Button,
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Typography,
} from '@mui/material';
import { useTranslation } from 'react-i18next';
import ErrorBanner from '../../../components/ErrorBanner';
import Modal from '../../../components/Modal';
import GrantCheckboxFields from './GrantCheckboxFields';
import { defaultGrant, sameGrant, type GrantFormState } from './grantForm';
import './GrantDialog.scss';

/** Who a grant is for: a user (`id` is the username) or a group. */
export interface GrantSubject {
  id: string;
  name: string;
}

/** Mounted by the modal only while it is open, so it starts from `initial` each time. */
function GrantForm({
  subjectLabel,
  candidates,
  initial,
  onClose,
  onSubmit,
}: {
  subjectLabel: string;
  candidates: readonly GrantSubject[];
  initial: { subject: GrantSubject; grant: GrantFormState } | null;
  onClose: () => void;
  onSubmit: (subjectId: string, grant: GrantFormState) => Promise<void>;
}) {
  const { t } = useTranslation();
  const labelId = useId();
  const [subjectId, setSubjectId] = useState(initial?.subject.id ?? '');
  const [grant, setGrant] = useState<GrantFormState>(initial?.grant ?? defaultGrant);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  // An existing grant can only be changed, and only once something is.
  const canSubmit = initial ? !sameGrant(grant, initial.grant) : subjectId !== '';

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!canSubmit) return;
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit(subjectId, grant);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setSubmitting(false);
    }
  };

  return (
    <Stack component="form" spacing={2} className="grant-dialog__form" onSubmit={handleSubmit}>
      <ErrorBanner message={error} />
      {initial ? (
        <Typography>
          {subjectLabel}: <strong>{initial.subject.name}</strong>
        </Typography>
      ) : (
        <FormControl size="small">
          <InputLabel id={labelId}>{subjectLabel}</InputLabel>
          <Select
            labelId={labelId}
            label={subjectLabel}
            value={subjectId}
            onChange={(e) => setSubjectId(e.target.value)}
          >
            {candidates.map((c) => (
              <MenuItem key={c.id} value={c.id}>
                {c.name}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      )}
      <GrantCheckboxFields
        value={grant}
        onChange={(patch) => setGrant((g) => ({ ...g, ...patch }))}
      />
      <Typography variant="caption" color="text.secondary">
        {t('permissionsPanel.versionNote')}
      </Typography>
      <Stack direction="row" spacing={1} className="grant-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" variant="contained" disabled={submitting || !canSubmit}>
          {initial ? t('common.save') : t('permissionsPanel.grant')}
        </Button>
      </Stack>
    </Stack>
  );
}

/** Creates a grant (`initial` null: pick who it is for) or changes an existing
 * one. `onSubmit` rejects with the error to show in the dialog. */
export default function GrantDialog({
  open,
  title,
  subjectLabel,
  candidates,
  initial,
  onClose,
  onSubmit,
}: {
  open: boolean;
  title: string;
  /** "User" or "Group". */
  subjectLabel: string;
  /** Who a new grant can be made for. */
  candidates: readonly GrantSubject[];
  initial: { subject: GrantSubject; grant: GrantFormState } | null;
  onClose: () => void;
  onSubmit: (subjectId: string, grant: GrantFormState) => Promise<void>;
}) {
  return (
    <Modal open={open} title={title} onClose={onClose}>
      <GrantForm
        subjectLabel={subjectLabel}
        candidates={candidates}
        initial={initial}
        onClose={onClose}
        onSubmit={onSubmit}
      />
    </Modal>
  );
}
