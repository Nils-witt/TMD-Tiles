import { useRef } from 'react';
import { Button } from '@mui/material';
import './UploadVersionButton.scss';

export default function UploadVersionButton({
  uploading,
  disabled = false,
  onFile,
}: {
  uploading: boolean;
  /** Set when the caller may not upload versions of the map, or it is synced. */
  disabled?: boolean;
  onFile: (file: File | undefined) => void;
}) {
  const inputRef = useRef<HTMLInputElement>(null);

  return (
    <>
      <Button
        size="small"
        disabled={uploading || disabled}
        onClick={() => inputRef.current?.click()}
      >
        Upload version
      </Button>
      <input
        ref={inputRef}
        type="file"
        className="upload-version-button__input"
        accept=".zip,.tar,.tar.gz,.tgz"
        tabIndex={-1}
        aria-hidden
        onChange={(e) => {
          onFile(e.target.files?.[0]);
          e.target.value = '';
        }}
      />
    </>
  );
}
