import { useEffect, useState } from 'react';
import { Box, Link, Typography } from '@mui/material';
import { useApi } from '../hooks/useApi';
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
        &copy; 2026 Nils Witt &middot; TileServe &middot;{' '}
        <Link
          href="https://github.com/Nils-witt/Tileserve-GO"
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
