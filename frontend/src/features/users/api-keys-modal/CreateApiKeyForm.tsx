import { Button, Stack, TextField } from '@mui/material';
import { isUuidV7 } from '../../../lib/uuid';
import './CreateApiKeyForm.scss';

export default function CreateApiKeyForm({
  id,
  name,
  pubkey,
  onIdChange,
  onNameChange,
  onPubkeyChange,
  onGenerate,
  onCreate,
}: {
  id: string;
  name: string;
  pubkey: string;
  onIdChange: (id: string) => void;
  onNameChange: (name: string) => void;
  onPubkeyChange: (pubkey: string) => void;
  onGenerate: () => void;
  onCreate: () => void;
}) {
  const idInvalid = id.trim() !== '' && !isUuidV7(id);
  return (
    <Stack direction="row" spacing={2} useFlexGap className="create-api-key-form">
      <TextField
        label="Key ID"
        size="small"
        placeholder="UUIDv7 — defaults to a fresh one"
        value={id}
        error={idInvalid}
        helperText={idInvalid ? 'Must be a UUIDv7' : undefined}
        onChange={(e) => onIdChange(e.target.value)}
      />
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
      <Button
        variant="contained"
        disabled={!id.trim() || idInvalid || !name.trim() || !pubkey.trim()}
        onClick={onCreate}
      >
        Create
      </Button>
    </Stack>
  );
}
