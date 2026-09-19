import { useState } from 'react';
import { Box } from '@mui/material';
import CreateGroupCard from './groups-tab/CreateGroupCard';
import GroupsListCard from './groups-tab/GroupsListCard';

export default function GroupsTab() {
  // Creation failures are shown above the group list.
  const [error, setError] = useState<string | null>(null);

  return (
    <Box>
      <CreateGroupCard onError={setError} />
      <GroupsListCard error={error} />
    </Box>
  );
}
