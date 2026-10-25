import { useMemo, useState } from 'react';
import { Autocomplete, Button, Stack, TextField, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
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
  const { t } = useTranslation();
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
      title: t('transferOwnerPanel.confirmTitle'),
      message: t('transferOwnerPanel.confirmMessage', { name: map.name, owner: newOwner }),
      confirmLabel: t('transferOwnerPanel.transfer'),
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
        {t('transferOwnerPanel.currentOwner', { owner: map.owner })}
      </Typography>
      <Stack direction="row" spacing={2} useFlexGap className="transfer-owner-panel__form">
        <Autocomplete
          freeSolo
          options={usernames}
          inputValue={owner}
          onInputChange={(_, value) => setOwner(value)}
          className="transfer-owner-panel__input"
          renderInput={(params) => (
            <TextField {...params} label={t('transferOwnerPanel.newOwnerLabel')} size="small" />
          )}
        />
        <Button variant="contained" disabled={!canTransfer} onClick={save}>
          {t('transferOwnerPanel.transfer')}
        </Button>
      </Stack>
    </>
  );
}
