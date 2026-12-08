import { Chip, Stack, Tooltip, Typography } from '@mui/material';
import type { McpTokenGrants } from '../../api/types';
import {
  MCP_ACCESS_KINDS,
  MCP_AREAS,
  ACCESS_LABELS,
  AREA_LABELS,
  grantsAnything,
} from '../../lib/mcpTokenGrants';
import '../../components/PermissionChips.scss';

/** Read-only summary of what an MCP token may do and which maps it reaches. */
export default function McpTokenGrantChips({
  grants,
  mapName,
}: {
  grants: McpTokenGrants;
  mapName: (uuid: string) => string;
}) {
  if (!grantsAnything(grants)) {
    return (
      <Typography variant="body2" color="text.secondary">
        No access
      </Typography>
    );
  }

  return (
    <Stack direction="row" spacing={0.5} useFlexGap className="permission-chips">
      {MCP_AREAS.filter((area) => grants[area].read).map((area) => (
        <Chip
          key={area}
          size="small"
          variant="outlined"
          label={`${AREA_LABELS[area]}: ${MCP_ACCESS_KINDS.filter((kind) => grants[area][kind])
            .map((kind) => ACCESS_LABELS[kind])
            .join(', ')}`}
        />
      ))}
      {grants.createMaps && <Chip size="small" variant="outlined" label="Create and copy maps" />}
      {grants.allMaps ? (
        <Chip size="small" label="All maps" />
      ) : (
        <Tooltip title={grants.mapIds.map(mapName).join(', ')}>
          <Chip
            size="small"
            label={
              grants.mapIds.length === 1
                ? `${grants.mapIds.length} map`
                : `${grants.mapIds.length} maps`
            }
          />
        </Tooltip>
      )}
    </Stack>
  );
}
