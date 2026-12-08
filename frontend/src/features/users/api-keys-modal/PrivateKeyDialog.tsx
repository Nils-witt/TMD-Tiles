import { useState } from 'react';
import {
  Alert,
  Button,
  Checkbox,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  Stack,
  TextField,
} from '@mui/material';
import { useTranslation } from 'react-i18next';
import CopyButton from '../../../components/CopyButton';
import './PrivateKeyDialog.scss';
import SymbolIcon from '@/components/symbols/SymbolIcon';

/** Shows a freshly generated private key, which the server never stores and
 * can't show again. There is no `onClose` on the Dialog, so Escape and clicks
 * outside do nothing: only "Done", enabled once the user confirms they have
 * saved the key, closes it. */
export default function PrivateKeyDialog({
  privateKeyPem,
  onClose,
}: {
  /** The key to show; null while the dialog is closed. */
  privateKeyPem: string | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [saved, setSaved] = useState(false);

  const download = () => {
    if (!privateKeyPem) return;
    const url = URL.createObjectURL(new Blob([privateKeyPem], { type: 'application/x-pem-file' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = 'tmd-tiles-private-key.pem';
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  const close = () => {
    setSaved(false);
    onClose();
  };

  return (
    <Dialog
      open={privateKeyPem !== null}
      maxWidth="md"
      fullWidth
      aria-labelledby="private-key-dialog-title"
    >
      <DialogTitle id="private-key-dialog-title">{t('privateKeyDialog.title')}</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Alert severity="warning">{t('privateKeyDialog.warning')}</Alert>
          <TextField
            label={t('privateKeyDialog.privateKeyLabel')}
            multiline
            minRows={8}
            fullWidth
            value={privateKeyPem ?? ''}
            slotProps={{
              input: { readOnly: true },
              htmlInput: { style: { fontFamily: 'monospace', fontSize: 12 } },
            }}
            onFocus={(e) => e.target.select()}
          />
          <Stack direction="row" spacing={1}>
            <CopyButton text={privateKeyPem ?? ''} />
            <Button size="small" startIcon={<SymbolIcon name="download" />} onClick={download}>
              {t('common.download')}
            </Button>
          </Stack>
        </Stack>
      </DialogContent>
      <DialogActions className="private-key-dialog__actions">
        <FormControlLabel
          control={<Checkbox checked={saved} onChange={(e) => setSaved(e.target.checked)} />}
          label={t('privateKeyDialog.savedConfirm')}
        />
        <Button variant="contained" disabled={!saved} onClick={close}>
          {t('privateKeyDialog.done')}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
