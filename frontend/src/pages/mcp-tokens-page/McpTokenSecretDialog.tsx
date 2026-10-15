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
  Typography,
} from '@mui/material';
import { useTranslation } from 'react-i18next';
import CopyButton from '../../components/CopyButton';
import './McpTokenSecretDialog.scss';

const monospace = { style: { fontFamily: 'monospace', fontSize: 12 } };

/** Shows a freshly created MCP token, which the server only stores as a hash
 * and can't show again, with a ready-to-run command to add it to Claude Code.
 * Like the private key dialog, only "Done" closes it, once the user confirms
 * they have saved the token. */
export default function McpTokenSecretDialog({
  token,
  onClose,
}: {
  /** The token to show; null while the dialog is closed. */
  token: string | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [saved, setSaved] = useState(false);

  const endpoint = `${window.location.origin}/mcp`;
  const command = `claude mcp add --transport http tileserve ${endpoint} --header "Authorization: Bearer ${token ?? ''}"`;

  const close = () => {
    setSaved(false);
    onClose();
  };

  return (
    <Dialog open={token !== null} maxWidth="md" fullWidth aria-labelledby="mcp-token-secret-title">
      <DialogTitle id="mcp-token-secret-title">{t('mcpTokens.secretTitle')}</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Alert severity="warning">{t('mcpTokens.secretWarning')}</Alert>
          <TextField
            label={t('mcpTokens.tokenLabel')}
            fullWidth
            value={token ?? ''}
            slotProps={{ input: { readOnly: true }, htmlInput: monospace }}
            onFocus={(e) => e.target.select()}
          />
          <Stack direction="row">
            <CopyButton text={token ?? ''} />
          </Stack>
          <Typography variant="body2" color="text.secondary">
            {t('mcpTokens.usage', { endpoint })}
          </Typography>
          <TextField
            label={t('mcpTokens.commandLabel')}
            multiline
            fullWidth
            value={command}
            slotProps={{ input: { readOnly: true }, htmlInput: monospace }}
            onFocus={(e) => e.target.select()}
          />
          <Stack direction="row">
            <CopyButton text={command} />
          </Stack>
        </Stack>
      </DialogContent>
      <DialogActions className="mcp-token-secret-dialog__actions">
        <FormControlLabel
          control={<Checkbox checked={saved} onChange={(e) => setSaved(e.target.checked)} />}
          label={t('mcpTokens.savedConfirm')}
        />
        <Button variant="contained" disabled={!saved} onClick={close}>
          {t('privateKeyDialog.done')}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
