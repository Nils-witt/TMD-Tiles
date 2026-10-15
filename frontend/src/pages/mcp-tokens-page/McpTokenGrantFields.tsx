import {
  Autocomplete,
  Checkbox,
  FormControl,
  FormControlLabel,
  FormLabel,
  Radio,
  RadioGroup,
  TextField,
  Typography,
} from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { McpTokenGrants } from '../../api/types';
import { useMaps } from '../../hooks/useMaps';
import {
  MCP_ACCESS_KINDS,
  MCP_AREAS,
  accessLabels,
  areaLabels,
  withAccess,
} from '../../lib/mcpTokenGrants';
import './McpTokenGrantFields.scss';

/** The grants of a new MCP token: read/write/delete per area, creating maps,
 * and which maps it reaches. Nothing is ticked to begin with. */
export default function McpTokenGrantFields({
  value,
  onChange,
}: {
  value: McpTokenGrants;
  onChange: (next: McpTokenGrants) => void;
}) {
  const { t } = useTranslation();
  const { maps, mapName } = useMaps();
  const areas = areaLabels(t);
  const kinds = accessLabels(t);

  return (
    <div className="mcp-token-grant-fields">
      <FormControl component="fieldset" variant="standard">
        <FormLabel component="legend">{t('mcpTokens.grantsLabel')}</FormLabel>
        <Typography variant="body2" color="text.secondary">
          {t('mcpTokens.grantsHelp')}
        </Typography>
        <div className="mcp-token-grant-fields__matrix" role="group">
          <span />
          {MCP_ACCESS_KINDS.map((kind) => (
            <Typography key={kind} variant="body2" className="mcp-token-grant-fields__kind">
              {kinds[kind]}
            </Typography>
          ))}
          {MCP_AREAS.map((area) => [
            <Typography key={area} variant="body2">
              {areas[area]}
            </Typography>,
            ...MCP_ACCESS_KINDS.map((kind) => (
              <Checkbox
                key={`${area}-${kind}`}
                size="small"
                checked={value[area][kind]}
                onChange={(e) =>
                  onChange({ ...value, [area]: withAccess(value[area], kind, e.target.checked) })
                }
                slotProps={{
                  input: {
                    'aria-label': t('mcpTokens.accessAria', {
                      access: kinds[kind],
                      area: areas[area],
                    }),
                  },
                }}
              />
            )),
          ])}
        </div>
        <FormControlLabel
          label={t('mcpTokens.createMaps')}
          control={
            <Checkbox
              size="small"
              checked={value.createMaps}
              onChange={(e) => onChange({ ...value, createMaps: e.target.checked })}
            />
          }
        />
      </FormControl>
      <FormControl component="fieldset" variant="standard">
        <FormLabel component="legend">{t('mcpTokens.mapsLabel')}</FormLabel>
        <RadioGroup
          value={value.allMaps ? 'all' : 'selected'}
          onChange={(e) => onChange({ ...value, allMaps: e.target.value === 'all' })}
        >
          <FormControlLabel
            value="selected"
            control={<Radio size="small" />}
            label={t('mcpTokens.selectedMaps')}
          />
          <FormControlLabel
            value="all"
            control={<Radio size="small" />}
            label={t('mcpTokens.allMaps')}
          />
        </RadioGroup>
        {!value.allMaps && (
          <Autocomplete
            multiple
            size="small"
            options={maps.map((m) => m.uuid)}
            getOptionLabel={mapName}
            value={value.mapIds}
            onChange={(_, mapIds) => onChange({ ...value, mapIds })}
            renderInput={(params) => (
              <TextField
                {...params}
                label={t('mcpTokens.selectMaps')}
                helperText={t('mcpTokens.selectedMapsHelp')}
              />
            )}
          />
        )}
      </FormControl>
    </div>
  );
}
