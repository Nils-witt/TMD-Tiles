import { type ReactNode, useEffect, useMemo, useState } from 'react';
import { Button, Paper, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material';
import ErrorBanner from '../../components/ErrorBanner.tsx';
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
import SymbolIcon from '@/components/symbols/SymbolIcon';

const TOOL_LABELS: Record<DrawTool, string> = {
  select: 'Select',
  point: 'Point',
  line: 'Line',
  polygon: 'Polygon',
};

const TOOLS: { tool: DrawTool; label: string; icon: ReactNode }[] = [
  {
    tool: 'select',
    label: TOOL_LABELS.select,
    icon: <SymbolIcon name="near_me" fontSize="small" />,
  },
  {
    tool: 'point',
    label: TOOL_LABELS.point,
    icon: <SymbolIcon name="location_on" fontSize="small" />,
  },
  {
    tool: 'line',
    label: TOOL_LABELS.line,
    icon: <SymbolIcon name="timeline" fontSize="small" />,
  },
  {
    tool: 'polygon',
    label: TOOL_LABELS.polygon,
    icon: <SymbolIcon name="pentagon" fontSize="small" />,
  },
];

function hint({ tool, vertices, features, selected }: LayerDraft): string {
  if (tool === 'select') {
    if (selected != null) {
      return 'Drag a vertex to move it, drag a small handle to add a vertex, right-click a vertex to remove it.';
    }
    return features.length === 0 ? 'Nothing to select yet.' : 'Click a shape to select it.';
  }
  if (tool === 'point') return 'Click the map to place points.';
  const missing = MIN_VERTICES[tool] - vertices.length;
  const toolLabel = TOOL_LABELS[tool].toLowerCase();
  if (vertices.length === 0) return `Click the map to start a ${toolLabel}.`;
  if (missing > 0) {
    return missing === 1
      ? `Click the map to add ${missing} more vertex.`
      : `Click the map to add ${missing} more vertices.`;
  }
  return 'Click to add vertices. Double-click or press Enter to finish.';
}

function shapeCount({ features }: LayerDraft): string {
  return features.length === 1 ? `${features.length} shape` : `${features.length} shapes`;
}

/** The first "Drawing", "Drawing 2", … that no layer is called yet. */
function suggestName(existing: readonly string[]): string {
  const base = 'Drawing';
  let name = base;
  for (let n = 2; existing.includes(name); n++) name = `${base} ${n}`;
  return name;
}

/** The tools for drawing a new GeoJSON layer on the map, or for editing an
 * existing one, shown while the user does. The map itself takes the clicks (see
 * `MapPreviewPage`). */
export default function LayerDrawPanel() {
  const { layers, layerDraft, saveLayerDraft, suggestLayerColor } = useMap();
  const { draft, canUndo, start, finishShape, deleteSelected, undo, discard } = layerDraft;
  const confirm = useConfirm();
  const [naming, setNaming] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const layerNames = useMemo(() => layers.map((l) => l.name), [layers]);

  // Enter finishes a line or polygon and Delete removes the selected shape,
  // unless the key is meant for a control or dialog.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (naming || saving) return;
      const target = e.target instanceof Element ? e.target : null;
      if (
        target?.closest('button, a, input, textarea, select, [contenteditable], [role="dialog"]')
      ) {
        return;
      }
      if (e.key === 'Enter') finishShape();
      else if (e.key === 'Delete' || e.key === 'Backspace') deleteSelected();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [finishShape, deleteSelected, naming, saving]);

  if (!draft) return null;

  const editing = draft.editing;
  const changed = canUndo || draft.vertices.length > 0;

  const onDiscard = async () => {
    if (changed) {
      const ok = await confirm({
        title: 'Discard drawing',
        message: editing
          ? `Discard your changes to "${editing.name}"? This cannot be undone.`
          : 'Discard everything drawn on the map? This cannot be undone.',
        confirmLabel: 'Discard',
        destructive: true,
      });
      if (!ok) return;
    }
    setError(null);
    discard();
  };

  // A layer being edited is saved under its own name; a new one asks for a name first.
  const onSave = async () => {
    if (!editing) {
      setNaming(true);
      return;
    }
    setError(null);
    setSaving(true);
    try {
      await saveLayerDraft(editing.name);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setSaving(false);
    }
  };

  const canSave = editing ? changed : hasShapes(draft);

  return (
    <>
      <Paper variant="outlined" className="layer-draw-panel">
        <Typography variant="subtitle2">
          {editing ? `Editing “${editing.name}”` : 'Draw a layer'}
        </Typography>
        <ToggleButtonGroup
          exclusive
          fullWidth
          size="small"
          value={draft.tool}
          aria-label="Tool"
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
        <ErrorBanner message={error} />
        <div className="layer-draw-panel__actions">
          <Button
            size="small"
            startIcon={<SymbolIcon name="undo" />}
            disabled={!canUndo}
            onClick={undo}
          >
            Undo
          </Button>
          {draft.tool === 'select' ? (
            <Button
              size="small"
              startIcon={<SymbolIcon name="delete" />}
              disabled={draft.selected == null}
              onClick={deleteSelected}
            >
              Delete shape
            </Button>
          ) : (
            <Button
              size="small"
              startIcon={<SymbolIcon name="check" />}
              disabled={!canFinishShape(draft)}
              onClick={finishShape}
            >
              Finish shape
            </Button>
          )}
          <span className="layer-draw-panel__spacer" />
          <Button
            size="small"
            color="error"
            startIcon={<SymbolIcon name="close" />}
            disabled={saving}
            onClick={() => void onDiscard()}
          >
            {editing ? 'Cancel' : 'Discard'}
          </Button>
          <Button
            size="small"
            variant="contained"
            startIcon={<SymbolIcon name="save" />}
            disabled={!canSave || saving}
            onClick={() => void onSave()}
          >
            {editing ? 'Save' : 'Save…'}
          </Button>
        </div>
      </Paper>
      <LayerDialog
        open={naming}
        initialName={suggestName(layerNames)}
        existingNames={layerNames}
        colorFor={suggestLayerColor}
        onClose={() => setNaming(false)}
        onSubmit={saveLayerDraft}
      />
    </>
  );
}
