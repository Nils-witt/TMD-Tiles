import { useState } from 'react';
import { Button, Stack, TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
import { useApi } from '../../hooks/useApi';
import type { MapSummary } from '../../api/types';
import ErrorBanner from '../../components/ErrorBanner';
import './TransferOwnerPanel.scss';

export default function TransferOwnerPanel({
  map,
  onSaved,
}: {
  map: MapSummary;
  onSaved: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const [owner, setOwner] = useState(map.owner);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  // Reset the form when a different map is shown.
  const [prevMap, setPrevMap] = useState(map);
  if (map !== prevMap) {
    setPrevMap(map);
    setOwner(map.owner);
    setError(null);
  }

  const save = async () => {
    if (!owner.trim() || owner.trim() === map.owner) return;
    setError(null);
    setSaving(true);
    try {
      await api.transferMapOwner(map.uuid, owner.trim());
      onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <ErrorBanner message={error} />
      <Stack direction="row" spacing={2} useFlexGap className="transfer-owner-panel__form">
        <TextField
          label={t('transferOwnerPanel.newOwnerLabel')}
          size="small"
          value={owner}
          onChange={(e) => setOwner(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') save();
          }}
        />
        <Button
          variant="contained"
          disabled={saving || !owner.trim() || owner.trim() === map.owner}
          onClick={save}
        >
          {t('transferOwnerPanel.transfer')}
        </Button>
      </Stack>
    </>
  );
}
