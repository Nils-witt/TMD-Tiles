import { useState } from 'react';
import { Box } from '@mui/material';
import ServerPublicKeyCard from './sync-page/ServerPublicKeyCard';
import RegisterRemoteCard from './sync-page/RegisterRemoteCard';
import SyncRemotesCard from './sync-page/SyncRemotesCard';

export default function SyncPage() {
  // Registration failures are shown above the remotes list, next to load errors.
  const [error, setError] = useState<string | null>(null);

  return (
    <Box>
      <ServerPublicKeyCard />
      <RegisterRemoteCard onError={setError} />
      <SyncRemotesCard error={error} />
    </Box>
  );
}
