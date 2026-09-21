import { useCallback, useMemo, useState } from 'react';
import {
  addVertex,
  finishShape,
  newDraft,
  switchTool,
  undo,
  type DrawTool,
  type LayerDraft,
} from './layerDraft';

export interface LayerDraftControls {
  /** The layer being drawn, or null when the user isn't drawing. */
  draft: LayerDraft | null;
  /** Starts drawing with `tool`, or switches the tool of the drawing in progress. */
  start: (tool: DrawTool) => void;
  /** Reacts to a click on the map: adds a point or a vertex. */
  click: (latitude: number, longitude: number) => void;
  /** Completes the line or polygon in progress. */
  finishShape: () => void;
  /** Removes the last vertex, or the last shape when no vertex is left. */
  undo: () => void;
  /** Throws the drawing away. */
  discard: () => void;
}

/** The layer the user is drawing on the map. It belongs to `key` (the map
 * version being shown) and is gone once another key is current. */
export function useLayerDraft(key: string | null): LayerDraftControls {
  const [state, setState] = useState<{ key: string; draft: LayerDraft } | null>(null);
  const draft = state && state.key === key ? state.draft : null;

  // Applies `fn` to the drawing in progress; does nothing when there is none.
  const update = useCallback(
    (fn: (draft: LayerDraft) => LayerDraft) =>
      setState((cur) => (cur && cur.key === key ? { key: cur.key, draft: fn(cur.draft) } : cur)),
    [key],
  );

  const start = useCallback(
    (tool: DrawTool) => {
      if (!key) return;
      setState((cur) => ({
        key,
        draft: cur?.key === key ? switchTool(cur.draft, tool) : newDraft(tool),
      }));
    },
    [key],
  );
  const click = useCallback(
    (latitude: number, longitude: number) => update((d) => addVertex(d, longitude, latitude)),
    [update],
  );
  const finish = useCallback(() => update(finishShape), [update]);
  const undoLast = useCallback(() => update(undo), [update]);
  const discard = useCallback(() => setState(null), []);

  // Stable while nothing changes: it goes into the map context's value.
  return useMemo(
    () => ({ draft, start, click, finishShape: finish, undo: undoLast, discard }),
    [draft, start, click, finish, undoLast, discard],
  );
}
