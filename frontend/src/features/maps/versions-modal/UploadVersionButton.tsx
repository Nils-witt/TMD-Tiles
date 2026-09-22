import { useRef } from 'react';
import { Button } from '@mui/material';
import { useTranslation } from 'react-i18next';
import './UploadVersionButton.scss';

export default function UploadVersionButton({
  uploading,
  disabled = false,
  onFile,
}: {
  uploading: boolean;
  /** Set for a map whose versions can't be uploaded (a synced map). */
  disabled?: boolean;
  onFile: (file: File | undefined) => void;
}) {
  const { t } = useTranslation();
  const inputRef = useRef<HTMLInputElement>(null);

  return (
    <>
      <Button
        size="small"
        disabled={uploading || disabled}
        onClick={() => inputRef.current?.click()}
      >
        {t('uploadVersionButton.upload')}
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
