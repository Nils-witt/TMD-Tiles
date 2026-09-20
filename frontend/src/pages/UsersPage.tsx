import { useState } from 'react';
import { Box } from '@mui/material';
import CreateUserCard from './users-page/CreateUserCard';
import UsersListCard from './users-page/UsersListCard';

export default function UsersPage() {
  // Creation failures are shown above the user list.
  const [error, setError] = useState<string | null>(null);

  return (
    <Box>
      <CreateUserCard onError={setError} />
      <UsersListCard error={error} />
    </Box>
  );
}
