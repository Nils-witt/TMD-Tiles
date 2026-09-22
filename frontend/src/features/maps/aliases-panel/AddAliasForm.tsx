import { Button, Stack, TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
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
  const { t } = useTranslation();
  return (
    <Stack direction="row" spacing={2} useFlexGap className="add-alias-form">
      <TextField
        label={t('aliases.nameLabel')}
        size="small"
        placeholder={t('aliases.namePlaceholder')}
        value={name}
        onChange={(e) => onNameChange(e.target.value)}
      />
      <TextField
        label={t('aliases.versionLabel')}
        size="small"
        placeholder={t('aliases.versionPlaceholder')}
        value={version}
        onChange={(e) => onVersionChange(e.target.value)}
      />
      <Button variant="contained" onClick={onSave}>
        {t('common.save')}
      </Button>
    </Stack>
  );
}
