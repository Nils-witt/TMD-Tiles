import { useEffect, useState } from 'react';
import { Box, Link, Typography } from '@mui/material';
import { useApi } from '../hooks/useApi';
import { APP_NAME } from '../lib/appName';
import { fetchBuildInfo } from '../lib/version';
import './Footer.scss';

export default function Footer() {
  const api = useApi();
  const [buildInfo, setBuildInfo] = useState('');

  useEffect(() => {
    fetchBuildInfo(api)
      .then(setBuildInfo)
      .catch(() => {});
  }, [api]);

  return (
    <Box component="footer" className="footer">
      <Typography variant="caption" color="text.secondary">
        &copy; 2026 Nils Witt &middot; {APP_NAME} &middot;{' '}
        <Link
          href="https://github.com/Nils-witt/TMD-Tiles"
          target="_blank"
          rel="noopener noreferrer"
          color="inherit"
        >
          GitHub
        </Link>
        {buildInfo}
      </Typography>
    </Box>
  );
}
