import { Chip, Stack, Tooltip, Typography } from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { McpTokenGrants } from '../../api/types';
import {
  MCP_ACCESS_KINDS,
  MCP_AREAS,
  accessLabels,
  areaLabels,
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
  const { t } = useTranslation();

  if (!grantsAnything(grants)) {
    return (
      <Typography variant="body2" color="text.secondary">
        {t('mcpTokens.noAccess')}
      </Typography>
    );
  }

  const areas = areaLabels(t);
  const kinds = accessLabels(t);

  return (
    <Stack direction="row" spacing={0.5} useFlexGap className="permission-chips">
      {MCP_AREAS.filter((area) => grants[area].read).map((area) => (
        <Chip
          key={area}
          size="small"
          variant="outlined"
          label={t('mcpTokens.areaChip', {
            area: areas[area],
            access: MCP_ACCESS_KINDS.filter((kind) => grants[area][kind])
              .map((kind) => kinds[kind])
              .join(', '),
          })}
        />
      ))}
      {grants.createMaps && (
        <Chip size="small" variant="outlined" label={t('mcpTokens.createMaps')} />
      )}
      {grants.allMaps ? (
        <Chip size="small" label={t('mcpTokens.allMapsChip')} />
      ) : (
        <Tooltip title={grants.mapIds.map(mapName).join(', ')}>
          <Chip size="small" label={t('mcpTokens.mapCount', { count: grants.mapIds.length })} />
        </Tooltip>
      )}
    </Stack>
  );
}
