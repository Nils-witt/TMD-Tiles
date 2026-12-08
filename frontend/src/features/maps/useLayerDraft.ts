import { useCallback, useMemo, useState } from 'react';
import type { GeoJSON } from 'geojson';
import {
  addVertex,
  deleteSelected,
  draftFromDocument,
  finishShape,
  moveHandle,
  newDraft,
  removeVertex,
  selectFeature,
  switchTool,
  type DrawTool,
  type LayerDraft,
} from './layerDraft';

export interface LayerDraftControls {
  /** The layer being drawn or edited, or null when the user isn't. */
  draft: LayerDraft | null;
  /** Whether there is a change to undo. */
  canUndo: boolean;
  /** Starts drawing a new layer with `tool`, or switches the tool of the drawing in progress. */
  start: (tool: DrawTool) => void;
  /** Starts editing the layer `name`, whose document is `doc`. */
  edit: (name: string, doc: GeoJSON) => void;
  /** Reacts to a click on the map: adds a point or a vertex. */
  click: (latitude: number, longitude: number) => void;
  /** Completes the line or polygon in progress. */
  finishShape: () => void;
  /** Selects the shape at `index` of the draft's shapes, or none with null. */
  select: (index: number | null) => void;
  /** Removes the selected shape. */
  deleteSelected: () => void;
  /** Drops the handle `id` (see `draftHandles`) of the selected shape at a position. */
  moveHandle: (id: string, latitude: number, longitude: number) => void;
  /** Removes the vertex behind the handle `id` of the selected shape. */
  removeVertex: (id: string) => void;
  /** Takes back the last change. */
  undo: () => void;
  /** Throws the drawing away. */
  discard: () => void;
}

// The most changes that can be undone.
const MAX_HISTORY = 100;

interface State {
  key: string;
  draft: LayerDraft;
  /** The drafts before each change, oldest first. */
  past: LayerDraft[];
}

/** The layer the user is drawing or editing on the map. It belongs to `key` (the
 * map version being shown) and is gone once another key is current. */
export function useLayerDraft(key: string | null): LayerDraftControls {
  const [state, setState] = useState<State | null>(null);
  const current = state && state.key === key ? state : null;

  // Applies `fn` to the draft in progress; does nothing when there is none.
  // Changes to the shapes can be undone; selecting and switching tools can't.
  const update = useCallback(
    (fn: (draft: LayerDraft) => LayerDraft) =>
      setState((cur) => {
        if (!cur || cur.key !== key) return cur;
        const draft = fn(cur.draft);
        if (draft === cur.draft) return cur;
        const changed =
          draft.features !== cur.draft.features || draft.vertices !== cur.draft.vertices;
        const past = changed ? [...cur.past, cur.draft].slice(-MAX_HISTORY) : cur.past;
        return { key: cur.key, draft, past };
      }),
    [key],
  );

  const active = current !== null;
  const start = useCallback(
    (tool: DrawTool) => {
      if (!key) return;
      if (active) update((d) => switchTool(d, tool));
      else setState({ key, draft: newDraft(tool), past: [] });
    },
    [key, active, update],
  );
  const edit = useCallback(
    (name: string, doc: GeoJSON) => {
      if (key) setState({ key, draft: draftFromDocument(name, doc), past: [] });
    },
    [key],
  );
  const click = useCallback(
    (latitude: number, longitude: number) => update((d) => addVertex(d, longitude, latitude)),
    [update],
  );
  const finish = useCallback(() => update(finishShape), [update]);
  const select = useCallback(
    (index: number | null) => update((d) => selectFeature(d, index)),
    [update],
  );
  const remove = useCallback(() => update(deleteSelected), [update]);
  const move = useCallback(
    (id: string, latitude: number, longitude: number) =>
      update((d) => moveHandle(d, id, longitude, latitude)),
    [update],
  );
  const removeHandleVertex = useCallback(
    (id: string) => update((d) => removeVertex(d, id)),
    [update],
  );
  const undo = useCallback(
    () =>
      setState((cur) => {
        if (!cur || cur.key !== key || cur.past.length === 0) return cur;
        return { key: cur.key, draft: cur.past[cur.past.length - 1]!, past: cur.past.slice(0, -1) };
      }),
    [key],
  );
  const discard = useCallback(() => setState(null), []);

  const draft = current?.draft ?? null;
  const canUndo = (current?.past.length ?? 0) > 0;

  // Stable while nothing changes: it goes into the map context's value.
  return useMemo(
    () => ({
      draft,
      canUndo,
      start,
      edit,
      click,
      finishShape: finish,
      select,
      deleteSelected: remove,
      moveHandle: move,
      removeVertex: removeHandleVertex,
      undo,
      discard,
    }),
    [
      draft,
      canUndo,
      start,
      edit,
      click,
      finish,
      select,
      remove,
      move,
      removeHandleVertex,
      undo,
      discard,
    ],
  );
}
