import { LinearProgress, Stack, Typography } from '@mui/material';
import { formatBytes } from '../../../lib/format';
import './UploadProgress.scss';

export default function UploadProgress({ loaded, total }: { loaded: number; total: number }) {
  return (
    <Stack direction="row" spacing={1} className="upload-progress">
      <LinearProgress
        variant={total ? 'determinate' : 'indeterminate'}
        value={total ? (loaded / total) * 100 : undefined}
        className="upload-progress__bar"
      />
      <Typography variant="caption" color="text.secondary" className="upload-progress__label">
        {total ? `${formatBytes(loaded)} / ${formatBytes(total)}` : 'Uploading…'}
      </Typography>
    </Stack>
  );
}
