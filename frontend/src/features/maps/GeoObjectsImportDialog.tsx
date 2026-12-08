import { type ChangeEvent, useMemo, useState } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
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
      setPlan(parseGeoObjectsCsv(await file.text(), existingUuids));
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
      {failed && (
        <Alert severity="warning">
          Some rows may already have been imported. Close this dialog and check the list before
          importing again, or the same rows would be created twice.
        </Alert>
      )}
      <Typography variant="body2" color="text.secondary">
        Required columns: name, latitude, longitude. Optional: uuid, externalId, street,
        housenumber, postcode, city, cityDistrict. A row whose uuid matches an existing object
        updates it; every other row creates a new one.
      </Typography>
      <div>
        <Button
          component="label"
          variant="outlined"
          startIcon={<SymbolIcon name="upload_file" />}
          disabled={submitting || failed}
        >
          Choose CSV file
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
              ? 'No valid rows to import.'
              : `${creates} to create, ${updates} to update.`}
            {plan.ignoredColumns.length > 0 &&
              ` Ignored columns: ${plan.ignoredColumns.join(', ')}.`}
          </Alert>
          {plan.errors.length > 0 && (
            <Alert severity="warning">
              {plan.errors.length === 1
                ? `${plan.errors.length} row will be skipped:`
                : `${plan.errors.length} rows will be skipped:`}
              <ul>
                {plan.errors.slice(0, MAX_LISTED_ERRORS).map((e) => (
                  <li key={e.line}>{`Line ${e.line}: ${e.message}`}</li>
                ))}
              </ul>
              {plan.errors.length > MAX_LISTED_ERRORS &&
                `…and ${plan.errors.length - MAX_LISTED_ERRORS} more.`}
            </Alert>
          )}
        </>
      )}
      <Stack direction="row" spacing={1} className="geo-object-dialog__actions">
        <Button onClick={onClose} disabled={submitting}>
          {failed ? 'Close' : 'Cancel'}
        </Button>
        <Button
          variant="contained"
          onClick={() => void handleImport()}
          disabled={submitting || failed || !plan || plan.items.length === 0}
        >
          Import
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
  return (
    <Modal open={open} title="Import CSV" onClose={onClose}>
      <ImportForm onClose={onClose} onSubmit={onSubmit} />
    </Modal>
  );
}
