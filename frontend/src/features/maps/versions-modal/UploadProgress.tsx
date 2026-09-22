import { Button, LinearProgress, Stack, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import { formatBytes } from '../../../lib/format';
import './UploadProgress.scss';

export default function UploadProgress({
  loaded,
  total,
  onCancel,
}: {
  loaded: number;
  total: number;
  onCancel?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Stack direction="row" spacing={1} className="upload-progress">
      <LinearProgress
        variant={total ? 'determinate' : 'indeterminate'}
        value={total ? (loaded / total) * 100 : undefined}
        className="upload-progress__bar"
      />
      <Typography variant="caption" color="text.secondary" className="upload-progress__label">
        {total ? `${formatBytes(loaded)} / ${formatBytes(total)}` : t('uploadProgress.uploading')}
      </Typography>
      {onCancel && (
        <Button size="small" onClick={onCancel}>
          {t('common.cancel')}
        </Button>
      )}
    </Stack>
  );
}
