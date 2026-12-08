import { Button, Stack, TextField } from '@mui/material';
import './AddAliasForm.scss';

export default function AddAliasForm({
  name,
  version,
  onNameChange,
  onVersionChange,
  onSave,
}: {
  name: string;
  version: string;
  onNameChange: (name: string) => void;
  onVersionChange: (version: string) => void;
  onSave: () => void;
}) {
  return (
    <Stack direction="row" spacing={2} useFlexGap className="add-alias-form">
      <TextField
        label="Alias name"
        size="small"
        placeholder="e.g. stable"
        value={name}
        onChange={(e) => onNameChange(e.target.value)}
      />
      <TextField
        label="Version"
        size="small"
        placeholder="e.g. 7"
        value={version}
        onChange={(e) => onVersionChange(e.target.value)}
      />
      <Button variant="contained" onClick={onSave}>
        Save
      </Button>
    </Stack>
  );
}
