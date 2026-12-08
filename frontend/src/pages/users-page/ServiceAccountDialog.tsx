import { type FormEvent, useState } from 'react';
import { Button, Stack, TextField } from '@mui/material';
import Modal from '../../components/Modal';

/** The names tmd-kit accepts for a service account. */
const SERVICE_ACCOUNT_NAME = /^[a-z][a-z0-9-]{0,62}$/;

/** Mounted by the modal only while it is open, so it starts fresh each time. */
function ServiceAccountForm({
  onClose,
  onOpen,
}: {
  onClose: () => void;
  onOpen: (name: string) => void;
}) {
  const [name, setName] = useState('');
  const valid = SERVICE_ACCOUNT_NAME.test(name);

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (!valid) return;
    onOpen(name);
    onClose();
  };

  return (
    <Stack component="form" spacing={3} onSubmit={handleSubmit}>
      <TextField
        label="Name"
        size="small"
        required
        autoFocus
        autoComplete="off"
        spellCheck={false}
        value={name}
        onChange={(e) => setName(e.target.value)}
        error={name !== '' && !valid}
        helperText="Lowercase letters, digits and dashes. The account is created on first use, without permissions. Only members of the admin group manage service accounts."
        slotProps={{ htmlInput: { maxLength: 63 } }}
      />
      <Stack direction="row" spacing={1} sx={{ justifyContent: 'flex-end' }}>
        <Button onClick={onClose}>Cancel</Button>
        <Button type="submit" variant="contained" disabled={!valid}>
          Open
        </Button>
      </Stack>
    </Stack>
  );
}

/** Asks an admin which service account to manage the tokens of. */
export default function ServiceAccountDialog({
  open,
  onClose,
  onOpen,
}: {
  open: boolean;
  onClose: () => void;
  onOpen: (name: string) => void;
}) {
  return (
    <Modal open={open} title="Service account" onClose={onClose}>
      <ServiceAccountForm onClose={onClose} onOpen={onOpen} />
    </Modal>
  );
}
