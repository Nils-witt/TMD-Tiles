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
  const [saved, setSaved] = useState(false);

  const endpoint = `${window.location.origin}/mcp`;
  const command = `claude mcp add --transport http tmd-tiles ${endpoint} --header "Authorization: Bearer ${token ?? ''}"`;

  const close = () => {
    setSaved(false);
    onClose();
  };

  return (
    <Dialog open={token !== null} maxWidth="md" fullWidth aria-labelledby="mcp-token-secret-title">
      <DialogTitle id="mcp-token-secret-title">Save your MCP token</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Alert severity="warning">
            This token is shown exactly once. The server only keeps a hash of it, so a lost token
            can't be recovered — revoke it and create a new one.
          </Alert>
          <TextField
            label="Token"
            fullWidth
            value={token ?? ''}
            slotProps={{ input: { readOnly: true }, htmlInput: monospace }}
            onFocus={(e) => e.target.select()}
          />
          <Stack direction="row">
            <CopyButton text={token ?? ''} />
          </Stack>
          <Typography variant="body2" color="text.secondary">
            {`Send it as “Authorization: Bearer <token>” to ${endpoint}. For Claude Code:`}
          </Typography>
          <TextField
            label="Command"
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
          label="I have saved this token"
        />
        <Button variant="contained" disabled={!saved} onClick={close}>
          Done
        </Button>
      </DialogActions>
    </Dialog>
  );
}
