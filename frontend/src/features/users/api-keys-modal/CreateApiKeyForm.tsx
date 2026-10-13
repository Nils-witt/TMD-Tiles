import { Button, Stack, TextField } from '@mui/material';
import { useTranslation } from 'react-i18next';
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
  const { t } = useTranslation();
  const idInvalid = id.trim() !== '' && !isUuidV7(id);
  return (
    <Stack direction="row" spacing={2} useFlexGap className="create-api-key-form">
      <TextField
        label={t('createApiKeyForm.idLabel')}
        size="small"
        placeholder={t('createApiKeyForm.idPlaceholder')}
        value={id}
        error={idInvalid}
        helperText={idInvalid ? t('createApiKeyForm.idNotV7') : undefined}
        onChange={(e) => onIdChange(e.target.value)}
      />
      <TextField
        label={t('common.name')}
        size="small"
        placeholder={t('createApiKeyForm.namePlaceholder')}
        value={name}
        onChange={(e) => onNameChange(e.target.value)}
      />
      <TextField
        label={t('createApiKeyForm.publicKeyLabel')}
        multiline
        minRows={3}
        placeholder="-----BEGIN PUBLIC KEY-----..."
        className="create-api-key-form__public-key"
        slotProps={{ htmlInput: { className: 'create-api-key-form__public-key-input' } }}
        value={pubkey}
        onChange={(e) => onPubkeyChange(e.target.value)}
      />
      <Button onClick={onGenerate}>{t('createApiKeyForm.generateKeyPair')}</Button>
      <Button
        variant="contained"
        disabled={!id.trim() || idInvalid || !name.trim() || !pubkey.trim()}
        onClick={onCreate}
      >
        {t('common.create')}
      </Button>
    </Stack>
  );
}
