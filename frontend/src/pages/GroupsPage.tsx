import { useState } from 'react';
import { Box } from '@mui/material';
import CreateGroupCard from './groups-page/CreateGroupCard';
import GroupsListCard from './groups-page/GroupsListCard';

export default function GroupsPage() {
  // Creation failures are shown above the group list.
  const [error, setError] = useState<string | null>(null);

  return (
    <Box>
      <CreateGroupCard onError={setError} />
      <GroupsListCard error={error} />
    </Box>
  );
}
