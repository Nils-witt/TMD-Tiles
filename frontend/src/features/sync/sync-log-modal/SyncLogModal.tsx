import { Box, Button, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { SyncRemote } from '../../../api/types';
import Modal from '../../../components/Modal';
import ErrorBanner from '../../../components/ErrorBanner';
import { fmtDate } from '../../../lib/format';
import { useSyncLog } from '../../../hooks/useSyncLog';
import './SyncLogModalContent.scss';

export default function SyncLogModal({
  remote,
  onClose,
}: {
  remote: SyncRemote | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const { entries, error, reloadLog } = useSyncLog(remote?.id ?? null);

  // Newest entry first, since that's the one an admin checking on a sync is
  // almost always looking for. Error-level entries are highlighted so a
  // failure stands out among routine lines.
  const lines = entries
    .slice()
    .reverse()
    .map((e, i) => {
      const line = `[${fmtDate(e.time)}] ${e.message}`;
      return (
        <Box
          key={i}
          component="span"
          className={
            e.level === 'error'
              ? 'sync-log-modal-content__line sync-log-modal-content__line--error'
              : 'sync-log-modal-content__line'
          }
        >
          {line}
        </Box>
      );
    });

  return (
    <Modal
      open={!!remote}
      title={
        remote ? t('syncLogModal.title', { name: remote.name }) : t('syncLogModal.titleDefault')
      }
      onClose={onClose}
      headerExtra={
        <Button size="small" onClick={reloadLog}>
          {t('syncLogModal.refresh')}
        </Button>
      }
    >
      <ErrorBanner message={error} />
      <Box component="pre" className="sync-log-modal-content__lines">
        {lines}
      </Box>
      {entries.length === 0 && (
        <Typography variant="body2" color="text.secondary">
          {t('syncLogModal.empty')}
        </Typography>
      )}
    </Modal>
  );
}
