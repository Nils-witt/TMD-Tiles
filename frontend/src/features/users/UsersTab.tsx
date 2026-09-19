import { useState } from 'react';
import { Box } from '@mui/material';
import CreateUserCard from './users-tab/CreateUserCard';
import UsersListCard from './users-tab/UsersListCard';

export default function UsersTab() {
  // Creation failures are shown above the user list.
  const [error, setError] = useState<string | null>(null);

  return (
    <Box>
      <CreateUserCard onError={setError} />
      <UsersListCard error={error} />
    </Box>
  );
}
