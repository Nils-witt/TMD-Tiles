import { type ReactNode, useEffect, useMemo, useState } from 'react';
import { Button, Paper, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material';
import CheckIcon from '@mui/icons-material/Check';
import CloseIcon from '@mui/icons-material/Close';
import PentagonIcon from '@mui/icons-material/Pentagon';
import PlaceIcon from '@mui/icons-material/Place';
import SaveIcon from '@mui/icons-material/Save';
import TimelineIcon from '@mui/icons-material/Timeline';
import UndoIcon from '@mui/icons-material/Undo';
import LayerDialog from '../../features/maps/LayerDialog.tsx';
import {
  canFinishShape,
  hasShapes,
  MIN_VERTICES,
  type DrawTool,
  type LayerDraft,
} from '../../features/maps/layerDraft.ts';
import { useConfirm } from '../../hooks/useConfirm.ts';
import { useMap } from '../../hooks/useMap.ts';
import './LayerDrawPanel.scss';

const TOOLS: { tool: DrawTool; label: string; icon: ReactNode }[] = [
  { tool: 'point', label: 'Point', icon: <PlaceIcon fontSize="small" /> },
  { tool: 'line', label: 'Line', icon: <TimelineIcon fontSize="small" /> },
  { tool: 'polygon', label: 'Polygon', icon: <PentagonIcon fontSize="small" /> },
];

function hint({ tool, vertices }: LayerDraft): string {
  if (tool === 'point') return 'Click the map to place points.';
  const missing = MIN_VERTICES[tool] - vertices.length;
  if (vertices.length === 0) return `Click the map to start a ${tool}.`;
  if (missing > 0)
    return `Click the map to add ${missing} more ${missing === 1 ? 'vertex' : 'vertices'}.`;
  return 'Click to add vertices. Double-click or press Enter to finish.';
}

function shapeCount(draft: LayerDraft): string {
  const n = draft.features.length;
  return `${n} ${n === 1 ? 'shape' : 'shapes'} drawn`;
}

/** The first "Drawing", "Drawing 2", … that no layer is called yet. */
function suggestName(existing: readonly string[]): string {
  let name = 'Drawing';
  for (let n = 2; existing.includes(name); n++) name = `Drawing ${n}`;
  return name;
}

/** The tools for drawing a GeoJSON layer on the map, shown while the user is
 * drawing. The map itself takes the clicks (see `MapPreviewPage`). */
export default function LayerDrawPanel() {
  const { layers, layerDraft, saveLayerDraft, suggestLayerColor } = useMap();
  const { draft, start, finishShape, undo, discard } = layerDraft;
  const confirm = useConfirm();
  const [saving, setSaving] = useState(false);
  const layerNames = useMemo(() => layers.map((l) => l.name), [layers]);

  // Enter finishes a line or polygon, unless it is meant for a control or dialog.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Enter' || saving) return;
      const target = e.target instanceof Element ? e.target : null;
      if (
        target?.closest('button, a, input, textarea, select, [contenteditable], [role="dialog"]')
      ) {
        return;
      }
      finishShape();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [finishShape, saving]);

  if (!draft) return null;

  const onDiscard = async () => {
    if (hasShapes(draft) || draft.vertices.length > 0) {
      const ok = await confirm({
        title: 'Discard drawing',
        message: 'Discard everything drawn on the map? This cannot be undone.',
        confirmLabel: 'Discard',
        destructive: true,
      });
      if (!ok) return;
    }
    discard();
  };

  return (
    <>
      <Paper variant="outlined" className="layer-draw-panel">
        <Typography variant="subtitle2">Draw a layer</Typography>
        <ToggleButtonGroup
          exclusive
          fullWidth
          size="small"
          value={draft.tool}
          aria-label="Shape to draw"
          // Clicking the selected tool reports null; the tool stays.
          onChange={(_, tool: DrawTool | null) => tool && start(tool)}
        >
          {TOOLS.map(({ tool, label, icon }) => (
            <ToggleButton key={tool} value={tool} aria-label={label}>
              {icon}
              &nbsp;{label}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
        <Typography variant="body2" color="text.secondary">
          {hint(draft)} {shapeCount(draft)}.
        </Typography>
        <div className="layer-draw-panel__actions">
          <Button
            size="small"
            startIcon={<UndoIcon />}
            disabled={draft.features.length === 0 && draft.vertices.length === 0}
            onClick={undo}
          >
            Undo
          </Button>
          <Button
            size="small"
            startIcon={<CheckIcon />}
            disabled={!canFinishShape(draft)}
            onClick={finishShape}
          >
            Finish shape
          </Button>
          <span className="layer-draw-panel__spacer" />
          <Button
            size="small"
            color="error"
            startIcon={<CloseIcon />}
            onClick={() => void onDiscard()}
          >
            Discard
          </Button>
          <Button
            size="small"
            variant="contained"
            startIcon={<SaveIcon />}
            disabled={!hasShapes(draft)}
            onClick={() => setSaving(true)}
          >
            Save…
          </Button>
        </div>
      </Paper>
      <LayerDialog
        open={saving}
        initialName={suggestName(layerNames)}
        existingNames={layerNames}
        colorFor={suggestLayerColor}
        onClose={() => setSaving(false)}
        onSubmit={saveLayerDraft}
      />
    </>
  );
}
