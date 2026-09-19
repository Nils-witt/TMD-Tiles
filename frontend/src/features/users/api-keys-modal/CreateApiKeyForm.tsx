import { Button, Stack, TextField } from '@mui/material';
import './CreateApiKeyForm.scss';

export default function CreateApiKeyForm({
  name,
  pubkey,
  onNameChange,
  onPubkeyChange,
  onGenerate,
  onCreate,
}: {
  name: string;
  pubkey: string;
  onNameChange: (name: string) => void;
  onPubkeyChange: (pubkey: string) => void;
  onGenerate: () => void;
  onCreate: () => void;
}) {
  return (
    <Stack direction="row" spacing={2} useFlexGap className="create-api-key-form">
      <TextField
        label="Name"
        size="small"
        placeholder="e.g. edge-server-01 sync"
        value={name}
        onChange={(e) => onNameChange(e.target.value)}
      />
      <TextField
        label="Public key (PEM)"
        multiline
        minRows={3}
        placeholder="-----BEGIN PUBLIC KEY-----..."
        className="create-api-key-form__public-key"
        slotProps={{ htmlInput: { className: 'create-api-key-form__public-key-input' } }}
        value={pubkey}
        onChange={(e) => onPubkeyChange(e.target.value)}
      />
      <Button onClick={onGenerate}>Generate key pair</Button>
      <Button variant="contained" disabled={!name.trim() || !pubkey.trim()} onClick={onCreate}>
        Create
      </Button>
    </Stack>
  );
}
