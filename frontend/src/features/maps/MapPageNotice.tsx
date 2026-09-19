import { Link } from 'react-router-dom';
import { Button, Paper, Typography } from '@mui/material';
import './MapPageNotice.scss';

/** Placeholder shown by the per-map pages while their map isn't available. */
export default function MapPageNotice({ message }: { message: string }) {
  return (
    <Paper className="map-page-notice">
      <Typography variant="body2" color="text.secondary">
        {message}
      </Typography>
      <Button component={Link} to="/ui/maps" size="small" className="map-page-notice__back-button">
        Back to maps
      </Button>
    </Paper>
  );
}
