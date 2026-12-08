import { useMemo, useState } from 'react';
import { Autocomplete, Button, Stack, TextField, Typography } from '@mui/material';
import { useApi } from '../../hooks/useApi';
import { useConfirm } from '../../hooks/useConfirm';
import { useUsers } from '../../hooks/useUsers';
import type { MapSummary } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import './TransferOwnerPanel.scss';

export default function TransferOwnerPanel({
  map,
  onSaved,
}: {
  map: MapSummary;
  onSaved: () => void | Promise<void>;
}) {
  const api = useApi();
  const confirm = useConfirm();
  const { users } = useUsers();
  const [owner, setOwner] = useState(map.owner);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const usernames = useMemo(() => users.map((u) => u.username), [users]);

  // Reset the form when a different map is shown, or its owner changed.
  const [prevMap, setPrevMap] = useState(map);
  if (map !== prevMap) {
    setPrevMap(map);
    setOwner(map.owner);
    setError(null);
  }

  const newOwner = owner.trim();
  const canTransfer = !saving && newOwner !== '' && newOwner !== map.owner;

  const save = async () => {
    if (!canTransfer) return;
    const ok = await confirm({
      title: 'Transfer ownership',
      message: `Make ${newOwner} the owner of “${map.name}”? Unless you are an admin, you can't change its owner or permissions afterwards.`,
      confirmLabel: 'Transfer',
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    setSaving(true);
    try {
      await api.transferMapOwner(map.uuid, newOwner);
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <ErrorBanner message={error} />
      <Typography variant="body2" className="transfer-owner-panel__current">
        {`Current owner: ${map.owner}`}
      </Typography>
      <Stack direction="row" spacing={2} useFlexGap className="transfer-owner-panel__form">
        <Autocomplete
          freeSolo
          options={usernames}
          inputValue={owner}
          onInputChange={(_, value) => setOwner(value)}
          className="transfer-owner-panel__input"
          renderInput={(params) => (
            <TextField {...params} label="New owner username" size="small" />
          )}
        />
        <Button variant="contained" disabled={!canTransfer} onClick={save}>
          Transfer
        </Button>
      </Stack>
    </>
  );
}
