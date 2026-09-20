import { Box } from '@mui/material';
import type { MapSummary } from '../../api/types';
import UserPermissionsSection from './permissions-panel/UserPermissionsSection';
import GroupPermissionsSection from './permissions-panel/GroupPermissionsSection';
import './PermissionsPanel.scss';

export default function PermissionsPanel({ map }: { map: MapSummary }) {
  return (
    <>
      <UserPermissionsSection map={map} />
      <GroupPermissionsSection map={map} />
      <Box className="permissions-panel__spacer" />
    </>
  );
}
