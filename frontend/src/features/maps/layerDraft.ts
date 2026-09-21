import type { Feature, FeatureCollection, Position } from 'geojson';

export type DrawTool = 'point' | 'line' | 'polygon';

/** A GeoJSON layer being drawn on the map: the shapes completed so far and
 * the vertices of the line or polygon still in progress (always empty for the
 * point tool, which completes a shape with every click). */
export interface LayerDraft {
  tool: DrawTool;
  features: Feature[];
  vertices: Position[];
}

/** Vertices a shape needs before it can be finished. */
export const MIN_VERTICES: Record<Exclude<DrawTool, 'point'>, number> = {
  line: 2,
  polygon: 3,
};

export function newDraft(tool: DrawTool): LayerDraft {
  return { tool, features: [], vertices: [] };
}

function feature(geometry: Feature['geometry']): Feature {
  return { type: 'Feature', properties: {}, geometry };
}

/** Whether the shape in progress has enough vertices to be finished. */
export function canFinishShape(draft: LayerDraft): boolean {
  return draft.tool !== 'point' && draft.vertices.length >= MIN_VERTICES[draft.tool];
}

/** Twice the signed area of the ring: positive when it runs counter-clockwise. */
function ringArea(ring: readonly Position[]): number {
  let sum = 0;
  for (let i = 0; i < ring.length; i++) {
    const [x1, y1] = ring[i];
    const [x2, y2] = ring[(i + 1) % ring.length];
    sum += x1 * y2 - x2 * y1;
  }
  return sum;
}

function polygonFeature(vertices: readonly Position[]): Feature {
  // RFC 7946: the exterior ring is closed and runs counter-clockwise.
  const ring = ringArea(vertices) < 0 ? [...vertices].reverse() : [...vertices];
  return feature({ type: 'Polygon', coordinates: [[...ring, ring[0]]] });
}

/** Adds a click at (`lng`, `lat`): a point is completed at once, any other
 * shape gets a vertex. A click on the same spot as the one before (the two
 * clicks of a double click) adds nothing. */
export function addVertex(draft: LayerDraft, lng: number, lat: number): LayerDraft {
  const lastShape = draft.features[draft.features.length - 1]?.geometry;
  const last =
    draft.tool === 'point'
      ? lastShape?.type === 'Point'
        ? lastShape.coordinates
        : undefined
      : draft.vertices[draft.vertices.length - 1];
  if (last && last[0] === lng && last[1] === lat) return draft;
  if (draft.tool === 'point') {
    return {
      ...draft,
      features: [...draft.features, feature({ type: 'Point', coordinates: [lng, lat] })],
    };
  }
  return { ...draft, vertices: [...draft.vertices, [lng, lat]] };
}

/** Completes the shape in progress; does nothing while it has too few vertices. */
export function finishShape(draft: LayerDraft): LayerDraft {
  if (!canFinishShape(draft)) return draft;
  const shape =
    draft.tool === 'line'
      ? feature({ type: 'LineString', coordinates: draft.vertices })
      : polygonFeature(draft.vertices);
  return { ...draft, features: [...draft.features, shape], vertices: [] };
}

/** Switches the tool. A shape in progress is completed when it can be and
 * dropped when it can't. */
export function switchTool(draft: LayerDraft, tool: DrawTool): LayerDraft {
  if (tool === draft.tool) return draft;
  return { ...finishShape(draft), tool, vertices: [] };
}

/** Removes the last vertex of the shape in progress, or when there is none the
 * last completed shape. */
export function undo(draft: LayerDraft): LayerDraft {
  if (draft.vertices.length > 0) return { ...draft, vertices: draft.vertices.slice(0, -1) };
  return { ...draft, features: draft.features.slice(0, -1) };
}

/** Whether there is anything to save: a completed shape, or one that can be finished. */
export function hasShapes(draft: LayerDraft): boolean {
  return draft.features.length > 0 || canFinishShape(draft);
}

/** The document to save: every completed shape, plus the one in progress when
 * it can be finished. */
export function draftDocument(draft: LayerDraft): FeatureCollection {
  return { type: 'FeatureCollection', features: finishShape(draft).features };
}

/** What to show on the map while drawing: the completed shapes, and the shape
 * in progress with a point on each vertex. */
export function draftPreview(draft: LayerDraft): FeatureCollection {
  const { features, vertices, tool } = draft;
  const preview: Feature[] = [...features];
  if (tool !== 'point' && vertices.length > 0) {
    if (vertices.length >= 2) {
      preview.push(
        tool === 'polygon' && vertices.length >= MIN_VERTICES.polygon
          ? polygonFeature(vertices)
          : feature({ type: 'LineString', coordinates: vertices }),
      );
    }
    for (const coordinates of vertices) preview.push(feature({ type: 'Point', coordinates }));
  }
  return { type: 'FeatureCollection', features: preview };
}
