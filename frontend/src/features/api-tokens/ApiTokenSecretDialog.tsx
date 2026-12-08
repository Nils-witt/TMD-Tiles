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
import './ApiTokenSecretDialog.scss';

const monospace = { style: { fontFamily: 'monospace', fontSize: 12 } };

/** Shows a freshly created API token, which the server only stores as a hash
 * and can't show again, with an example request. Like the MCP token dialog,
 * only "Done" closes it, once the user confirms they have saved the token. */
export default function ApiTokenSecretDialog({
  token,
  onClose,
}: {
  /** The token to show; null while the dialog is closed. */
  token: string | null;
  onClose: () => void;
}) {
  const [saved, setSaved] = useState(false);

  const example = `curl -H "Authorization: Bearer ${token ?? ''}" ${window.location.origin}/maps`;

  const close = () => {
    setSaved(false);
    onClose();
  };

  return (
    <Dialog open={token !== null} maxWidth="md" fullWidth aria-labelledby="api-token-secret-title">
      <DialogTitle id="api-token-secret-title">Save your API token</DialogTitle>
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
            {
              "Send it as “Authorization: Bearer <token>”, or as “?token=<token>” where a header can't be set, such as in tile URLs. For example:"
            }
          </Typography>
          <TextField
            label="Example"
            multiline
            fullWidth
            value={example}
            slotProps={{ input: { readOnly: true }, htmlInput: monospace }}
            onFocus={(e) => e.target.select()}
          />
          <Stack direction="row">
            <CopyButton text={example} />
          </Stack>
        </Stack>
      </DialogContent>
      <DialogActions className="api-token-secret-dialog__actions">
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
