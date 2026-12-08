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
import type { McpTokenGrants } from '../../api/types';
import { useMaps } from '../../hooks/useMaps';
import {
  MCP_ACCESS_KINDS,
  MCP_AREAS,
  ACCESS_LABELS,
  AREA_LABELS,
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
  const { maps, mapName } = useMaps();

  return (
    <div className="mcp-token-grant-fields">
      <FormControl component="fieldset" variant="standard">
        <FormLabel component="legend">Access</FormLabel>
        <Typography variant="body2" color="text.secondary">
          Nothing is allowed unless you tick it. Write and delete include read. Access can't be
          changed later; create a new token instead.
        </Typography>
        <div className="mcp-token-grant-fields__matrix" role="group">
          <span />
          {MCP_ACCESS_KINDS.map((kind) => (
            <Typography key={kind} variant="body2" className="mcp-token-grant-fields__kind">
              {ACCESS_LABELS[kind]}
            </Typography>
          ))}
          {MCP_AREAS.map((area) => [
            <Typography key={area} variant="body2">
              {AREA_LABELS[area]}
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
                    'aria-label': `${ACCESS_LABELS[kind]} ${AREA_LABELS[area]}`,
                  },
                }}
              />
            )),
          ])}
        </div>
        <FormControlLabel
          label="Create and copy maps"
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
        <FormLabel component="legend">Maps</FormLabel>
        <RadioGroup
          value={value.allMaps ? 'all' : 'selected'}
          onChange={(e) => onChange({ ...value, allMaps: e.target.value === 'all' })}
        >
          <FormControlLabel
            value="selected"
            control={<Radio size="small" />}
            label="Only these maps"
          />
          <FormControlLabel
            value="all"
            control={<Radio size="small" />}
            label="All maps I can see"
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
                label="Maps"
                helperText="Maps the token creates or copies are added automatically."
              />
            )}
          />
        )}
      </FormControl>
    </div>
  );
}
