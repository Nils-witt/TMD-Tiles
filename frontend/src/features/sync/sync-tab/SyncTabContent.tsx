import { useState } from 'react';
import { Box } from '@mui/material';
import ServerPublicKeyCard from './ServerPublicKeyCard';
import RegisterRemoteCard from './RegisterRemoteCard';
import SyncRemotesCard from './SyncRemotesCard';

export default function SyncTabContent() {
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
