import { Button } from '@mui/material';
import './UploadVersionButton.scss';

export default function UploadVersionButton({
  uploading,
  onFile,
}: {
  uploading: boolean;
  onFile: (file: File | undefined) => void;
}) {
  return (
    <>
      <Button
        size="small"
        disabled={uploading}
        onClick={() => document.getElementById('versions-upload-input')?.click()}
      >
        Upload version
      </Button>
      <input
        id="versions-upload-input"
        type="file"
        className="upload-version-button__input"
        accept=".zip,.tar,.tar.gz,.tgz"
        onChange={(e) => {
          onFile(e.target.files?.[0]);
          e.target.value = '';
        }}
      />
    </>
  );
}
