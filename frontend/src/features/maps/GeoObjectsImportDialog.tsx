import { type ChangeEvent, useMemo, useState } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import ErrorBanner from '../../components/ErrorBanner';
import Modal from '../../components/Modal';
import './GeoObjectDialog.scss';
import {
  type GeoObjectImportItem,
  type GeoObjectImportPlan,
  parseGeoObjectsCsv,
} from './geoObjectsCsv.ts';
import { useMap } from '../../hooks/useMap.ts';
import SymbolIcon from '@/components/symbols/SymbolIcon';

const MAX_LISTED_ERRORS = 10;

/** Mounted by the modal only while it is open, so it starts without a file each time. */
function ImportForm({
  onClose,
  onSubmit,
}: {
  onClose: () => void;
  onSubmit: (items: GeoObjectImportItem[]) => Promise<void>;
}) {
  const { t } = useTranslation();
  const { geoObjects } = useMap();
  const existingUuids = useMemo(() => new Set(geoObjects.map((o) => o.uuid)), [geoObjects]);

  const [fileName, setFileName] = useState<string | null>(null);
  const [plan, setPlan] = useState<GeoObjectImportPlan | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  // After a failed import some rows may already be written; importing again
  // would create those a second time, so the user has to reopen the dialog.
  const [failed, setFailed] = useState(false);

  const handleFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = ''; // so choosing the same file again re-reads it
    if (!file) return;
    setError(null);
    try {
      setPlan(parseGeoObjectsCsv(await file.text(), existingUuids, t));
      setFileName(file.name);
    } catch (err) {
      setPlan(null);
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const creates = plan?.items.filter((i) => !i.uuid).length ?? 0;
  const updates = (plan?.items.length ?? 0) - creates;

  const handleImport = async () => {
    if (!plan || plan.items.length === 0) return;
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit(plan.items);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setFailed(true);
      setSubmitting(false);
    }
  };

  return (
    <Stack spacing={2} className="geo-object-dialog__form">
      <ErrorBanner message={error} />
      {failed && <Alert severity="warning">{t('geoObjectsImportDialog.failedWarning')}</Alert>}
      <Typography variant="body2" color="text.secondary">
        {t('geoObjectsImportDialog.description')}
      </Typography>
      <div>
        <Button
          component="label"
          variant="outlined"
          startIcon={<SymbolIcon name="upload_file" />}
          disabled={submitting || failed}
        >
          {t('geoObjectsImportDialog.chooseFile')}
          <input hidden type="file" accept=".csv,text/csv" onChange={(e) => void handleFile(e)} />
        </Button>
        {fileName && (
          <Typography component="span" variant="body2" sx={{ ml: 1.5 }}>
            {fileName}
          </Typography>
        )}
      </div>
      {plan?.fatal && <Alert severity="error">{plan.fatal}</Alert>}
      {plan && !plan.fatal && (
        <>
          <Alert severity={plan.items.length > 0 ? 'info' : 'warning'}>
            {plan.items.length === 0
              ? t('geoObjectsImportDialog.noValidRows')
              : t('geoObjectsImportDialog.summary', { creates, updates })}
            {plan.ignoredColumns.length > 0 &&
              t('geoObjectsImportDialog.ignoredColumns', {
                columns: plan.ignoredColumns.join(', '),
              })}
          </Alert>
          {plan.errors.length > 0 && (
            <Alert severity="warning">
              {t('geoObjectsImportDialog.rowsSkipped', { count: plan.errors.length })}
              <ul>
                {plan.errors.slice(0, MAX_LISTED_ERRORS).map((e) => (
                  <li key={e.line}>
                    {t('geoObjectsImportDialog.lineError', { line: e.line, message: e.message })}
                  </li>
                ))}
              </ul>
              {plan.errors.length > MAX_LISTED_ERRORS &&
                t('geoObjectsImportDialog.moreErrors', {
                  count: plan.errors.length - MAX_LISTED_ERRORS,
                })}
            </Alert>
          )}
        </>
      )}
      <Stack direction="row" spacing={1} className="geo-object-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          {failed ? t('common.close') : t('common.cancel')}
        </Button>
        <Button
          variant="contained"
          onClick={() => void handleImport()}
          disabled={submitting || failed || !plan || plan.items.length === 0}
        >
          {t('geoObjectsImportDialog.import')}
        </Button>
      </Stack>
    </Stack>
  );
}

/** Imports geo objects from a CSV file, after showing what it would do. */
export default function GeoObjectsImportDialog({
  open,
  onClose,
  onSubmit,
}: {
  open: boolean;
  onClose: () => void;
  onSubmit: (items: GeoObjectImportItem[]) => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <Modal open={open} title={t('geoObjectsImportDialog.title')} onClose={onClose}>
      <ImportForm onClose={onClose} onSubmit={onSubmit} />
    </Modal>
  );
}
