import { type ReactNode, useEffect, useMemo, useState } from 'react';
import { Button, Paper, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material';
import CheckIcon from '@mui/icons-material/Check';
import CloseIcon from '@mui/icons-material/Close';
import DeleteIcon from '@mui/icons-material/Delete';
import NearMeIcon from '@mui/icons-material/NearMe';
import PentagonIcon from '@mui/icons-material/Pentagon';
import PlaceIcon from '@mui/icons-material/Place';
import SaveIcon from '@mui/icons-material/Save';
import TimelineIcon from '@mui/icons-material/Timeline';
import UndoIcon from '@mui/icons-material/Undo';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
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

function tools(t: TFunction): { tool: DrawTool; label: string; icon: ReactNode }[] {
  return [
    {
      tool: 'select',
      label: t('layerDrawPanel.tools.select'),
      icon: <NearMeIcon fontSize="small" />,
    },
    { tool: 'point', label: t('layerDrawPanel.tools.point'), icon: <PlaceIcon fontSize="small" /> },
    {
      tool: 'line',
      label: t('layerDrawPanel.tools.line'),
      icon: <TimelineIcon fontSize="small" />,
    },
    {
      tool: 'polygon',
      label: t('layerDrawPanel.tools.polygon'),
      icon: <PentagonIcon fontSize="small" />,
    },
  ];
}

function hint({ tool, vertices, features, selected }: LayerDraft, t: TFunction): string {
  if (tool === 'select') {
    if (selected != null) {
      return t('layerDrawPanel.hintSelectEditing');
    }
    return features.length === 0
      ? t('layerDrawPanel.hintNothingToSelect')
      : t('layerDrawPanel.hintClickToSelect');
  }
  if (tool === 'point') return t('layerDrawPanel.hintClickToPlacePoints');
  const missing = MIN_VERTICES[tool] - vertices.length;
  const toolLabel = t(`layerDrawPanel.tools.${tool}`).toLowerCase();
  if (vertices.length === 0) return t('layerDrawPanel.hintStartShape', { tool: toolLabel });
  if (missing > 0) {
    return t('layerDrawPanel.hintAddVertices', { count: missing });
  }
  return t('layerDrawPanel.hintFinishShape');
}

function shapeCount({ features }: LayerDraft, t: TFunction): string {
  return t('layerDrawPanel.shapeCount', { count: features.length });
}

/** The first "Drawing", "Drawing 2", … that no layer is called yet. */
function suggestName(existing: readonly string[], t: TFunction): string {
  const base = t('layerDrawPanel.drawingName');
  let name = base;
  for (let n = 2; existing.includes(name); n++) name = `${base} ${n}`;
  return name;
}

/** The tools for drawing a new GeoJSON layer on the map, or for editing an
 * existing one, shown while the user does. The map itself takes the clicks (see
 * `MapPreviewPage`). */
export default function LayerDrawPanel() {
  const { t } = useTranslation();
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
        title: t('layerDrawPanel.discardTitle'),
        message: editing
          ? t('layerDrawPanel.discardEditingMessage', { name: editing.name })
          : t('layerDrawPanel.discardNewMessage'),
        confirmLabel: t('layerDrawPanel.discard'),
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
          {editing
            ? t('layerDrawPanel.editingLayer', { name: editing.name })
            : t('layerDrawPanel.drawLayer')}
        </Typography>
        <ToggleButtonGroup
          exclusive
          fullWidth
          size="small"
          value={draft.tool}
          aria-label={t('layerDrawPanel.toolAria')}
          // Clicking the selected tool reports null; the tool stays.
          onChange={(_, tool: DrawTool | null) => tool && start(tool)}
        >
          {tools(t).map(({ tool, label, icon }) => (
            <ToggleButton key={tool} value={tool} aria-label={label}>
              {icon}
              &nbsp;{label}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
        <Typography variant="body2" color="text.secondary">
          {hint(draft, t)} {shapeCount(draft, t)}.
        </Typography>
        <ErrorBanner message={error} />
        <div className="layer-draw-panel__actions">
          <Button size="small" startIcon={<UndoIcon />} disabled={!canUndo} onClick={undo}>
            {t('layerDrawPanel.undo')}
          </Button>
          {draft.tool === 'select' ? (
            <Button
              size="small"
              startIcon={<DeleteIcon />}
              disabled={draft.selected == null}
              onClick={deleteSelected}
            >
              {t('layerDrawPanel.deleteShape')}
            </Button>
          ) : (
            <Button
              size="small"
              startIcon={<CheckIcon />}
              disabled={!canFinishShape(draft)}
              onClick={finishShape}
            >
              {t('layerDrawPanel.finishShape')}
            </Button>
          )}
          <span className="layer-draw-panel__spacer" />
          <Button
            size="small"
            color="error"
            startIcon={<CloseIcon />}
            disabled={saving}
            onClick={() => void onDiscard()}
          >
            {editing ? t('common.cancel') : t('layerDrawPanel.discard')}
          </Button>
          <Button
            size="small"
            variant="contained"
            startIcon={<SaveIcon />}
            disabled={!canSave || saving}
            onClick={() => void onSave()}
          >
            {editing ? t('common.save') : t('layerDrawPanel.saveEllipsis')}
          </Button>
        </div>
      </Paper>
      <LayerDialog
        open={naming}
        initialName={suggestName(layerNames, t)}
        existingNames={layerNames}
        colorFor={suggestLayerColor}
        onClose={() => setNaming(false)}
        onSubmit={saveLayerDraft}
      />
    </>
  );
}
