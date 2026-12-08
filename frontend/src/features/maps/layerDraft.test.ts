import { describe, expect, it } from 'vitest';
import type { Polygon } from 'geojson';
import {
  addVertex,
  draftDocument,
  draftFromDocument,
  draftHandles,
  finishShape,
  hasShapes,
  moveHandle,
  newDraft,
  removeVertex,
  selectFeature,
  switchTool,
  type LayerDraft,
} from './layerDraft';

/** A draft with the polygon through `vertices` finished and selected. */
function selectedPolygon(vertices: [number, number][]): LayerDraft {
  let draft = newDraft('polygon');
  for (const [lng, lat] of vertices) draft = addVertex(draft, lng, lat);
  return selectFeature(switchTool(draft, 'select'), 0);
}

const ringOf = (draft: LayerDraft, index = 0) =>
  (draft.features[index]!.geometry as Polygon).coordinates[0];

describe('drawing', () => {
  it('ignores the second click of a double click', () => {
    const draft = addVertex(addVertex(newDraft('line'), 1, 2), 1, 2);
    expect(draft.vertices).toEqual([[1, 2]]);
  });

  it('finishes a polygon only once it has three vertices', () => {
    let draft = addVertex(addVertex(newDraft('polygon'), 0, 0), 1, 0);
    expect(finishShape(draft)).toBe(draft);
    expect(hasShapes(draft)).toBe(false);

    draft = addVertex(draft, 1, 1);
    expect(hasShapes(draft)).toBe(true);
    expect(finishShape(draft).features).toHaveLength(1);
  });

  it('closes a polygon counter-clockwise, as RFC 7946 asks', () => {
    // Clockwise input: (0,0) → (0,1) → (1,1) → (1,0).
    const draft = selectedPolygon([
      [0, 0],
      [0, 1],
      [1, 1],
      [1, 0],
    ]);
    expect(ringOf(draft)).toEqual([
      [1, 0],
      [1, 1],
      [0, 1],
      [0, 0],
      [1, 0],
    ]);
  });

  it('drops a shape in progress that is too small when the tool changes', () => {
    const draft = switchTool(addVertex(newDraft('line'), 0, 0), 'point');
    expect(draft.vertices).toEqual([]);
    expect(draft.features).toEqual([]);
  });

  it('saves the shape in progress along with the members of the edited document', () => {
    const editing = draftFromDocument('roads', {
      type: 'FeatureCollection',
      features: [],
      bbox: [0, 0, 1, 1],
      crs: { type: 'name' },
    } as never);
    const draft = addVertex(addVertex(switchTool(editing, 'line'), 0, 0), 1, 1);

    const doc = draftDocument(draft);
    expect(doc).toEqual({
      type: 'FeatureCollection',
      crs: { type: 'name' },
      features: [
        {
          type: 'Feature',
          properties: {},
          geometry: {
            type: 'LineString',
            coordinates: [
              [0, 0],
              [1, 1],
            ],
          },
        },
      ],
    });
  });
});

describe('editing a selected shape', () => {
  const triangle = selectedPolygon([
    [0, 0],
    [2, 0],
    [0, 2],
  ]);

  it('has a handle on every vertex and between neighbours, the ring closed', () => {
    const handles = draftHandles(triangle);
    expect(handles.filter((h) => h.kind === 'vertex').map((h) => h.position)).toEqual([
      [0, 0],
      [2, 0],
      [0, 2],
    ]);
    expect(handles.filter((h) => h.kind === 'midpoint').map((h) => h.position)).toEqual([
      [1, 0],
      [1, 1],
      [0, 1],
    ]);
  });

  it('moves a vertex and keeps the ring closed', () => {
    const moved = moveHandle(triangle, 'v:0:0', -1, -1);
    expect(ringOf(moved)).toEqual([
      [-1, -1],
      [2, 0],
      [0, 2],
      [-1, -1],
    ]);
  });

  it('turns a dragged midpoint into a new vertex', () => {
    const moved = moveHandle(triangle, 'm:0:0', 1, -1);
    expect(ringOf(moved)).toEqual([
      [0, 0],
      [1, -1],
      [2, 0],
      [0, 2],
      [0, 0],
    ]);
  });

  it('refuses to remove a vertex the polygon needs', () => {
    expect(removeVertex(triangle, 'v:0:1')).toBe(triangle);
  });

  it('ignores a handle that does not exist', () => {
    expect(moveHandle(triangle, 'v:3:0', 5, 5)).toBe(triangle);
  });
});
