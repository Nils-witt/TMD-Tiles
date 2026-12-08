import type { Feature, FeatureCollection, GeoJSON, Geometry, Position } from 'geojson';

/** `select` picks a shape to edit; the others draw new shapes. */
export type DrawTool = 'select' | 'point' | 'line' | 'polygon';

/** The tools that build a shape out of several clicks. */
type ShapeTool = 'line' | 'polygon';

/** A GeoJSON layer being drawn or edited on the map: its shapes, the
 * vertices of the line or polygon still in progress, and the selected shape. */
export interface LayerDraft {
  tool: DrawTool;
  features: Feature[];
  /** Vertices of the line or polygon being drawn; empty for every other tool. */
  vertices: Position[];
  /** Index in `features` of the selected shape; only set while `tool` is `select`. */
  selected: number | null;
  /** The existing layer being edited, or null for a new one. `members` are the
   * members of its document besides `features` (like `crs`), kept when saving. */
  editing: { name: string; members: Record<string, unknown> } | null;
}

/** Vertices a shape needs before it can be finished. */
export const MIN_VERTICES: Record<ShapeTool, number> = {
  line: 2,
  polygon: 3,
};

function isShapeTool(tool: DrawTool): tool is ShapeTool {
  return tool === 'line' || tool === 'polygon';
}

export function newDraft(tool: DrawTool): LayerDraft {
  return { tool, features: [], vertices: [], selected: null, editing: null };
}

/** A draft for editing the layer `name`, whose document is `doc`. */
export function draftFromDocument(name: string, doc: GeoJSON): LayerDraft {
  let features: Feature[];
  if (doc.type === 'FeatureCollection') {
    features = Array.isArray(doc.features) ? doc.features : [];
  } else if (doc.type === 'Feature') {
    features = [doc];
  } else {
    features = [{ type: 'Feature', properties: {}, geometry: doc }];
  }
  // A bounding box would be stale as soon as a shape moves.
  const skipped = ['type', 'features', 'bbox'];
  const members = Object.fromEntries(
    doc.type === 'FeatureCollection'
      ? Object.entries(doc).filter(([key]) => !skipped.includes(key))
      : [],
  );
  return { ...newDraft('select'), features, editing: { name, members } };
}

function feature(geometry: Geometry): Feature {
  return { type: 'Feature', properties: {}, geometry };
}

/** Whether the shape in progress has enough vertices to be finished. */
export function canFinishShape(draft: LayerDraft): boolean {
  return isShapeTool(draft.tool) && draft.vertices.length >= MIN_VERTICES[draft.tool];
}

/** A position's longitude and latitude: RFC 7946 positions have at least two elements. */
function xy(position: Position | undefined): [number, number] {
  return position as [number, number];
}

/** Twice the signed area of the ring: positive when it runs counter-clockwise. */
function ringArea(ring: readonly Position[]): number {
  let sum = 0;
  for (let i = 0; i < ring.length; i++) {
    const [x1, y1] = xy(ring[i]);
    const [x2, y2] = xy(ring[(i + 1) % ring.length]);
    sum += x1 * y2 - x2 * y1;
  }
  return sum;
}

function closeRing(ring: readonly Position[]): Position[] {
  return [...ring, ring[0]!];
}

function polygonFeature(vertices: readonly Position[]): Feature {
  // RFC 7946: the exterior ring is closed and runs counter-clockwise.
  const ring = ringArea(vertices) < 0 ? [...vertices].reverse() : vertices;
  return feature({ type: 'Polygon', coordinates: [closeRing(ring)] });
}

/** Adds a click at (`lng`, `lat`): a point is completed at once, a line or
 * polygon gets a vertex. A click on the same spot as the one before (the two
 * clicks of a double click) adds nothing. */
export function addVertex(draft: LayerDraft, lng: number, lat: number): LayerDraft {
  if (draft.tool === 'select') return draft;
  const lastShape = draft.features[draft.features.length - 1]?.geometry;
  const last =
    draft.tool === 'point'
      ? lastShape?.type === 'Point'
        ? lastShape.coordinates
        : undefined
      : draft.vertices[draft.vertices.length - 1];
  if (last && last[0] === lng && last[1] === lat) return draft;
  if (draft.tool === 'point') {
    const point = feature({ type: 'Point', coordinates: [lng, lat] });
    return { ...draft, features: [...draft.features, point] };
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
  const done = finishShape(draft);
  return {
    ...done,
    tool,
    vertices: done.vertices.length > 0 ? [] : done.vertices,
    selected: null,
  };
}

/** Selects the shape at `index` (or none with null). Only the select tool selects. */
export function selectFeature(draft: LayerDraft, index: number | null): LayerDraft {
  if (draft.tool !== 'select') return draft;
  const selected = index != null && draft.features[index]?.geometry ? index : null;
  return selected === draft.selected ? draft : { ...draft, selected };
}

/** Removes the selected shape. */
export function deleteSelected(draft: LayerDraft): LayerDraft {
  if (draft.selected == null) return draft;
  return {
    ...draft,
    features: draft.features.filter((_, i) => i !== draft.selected),
    selected: null,
  };
}

// ---- vertices of a shape ---------------------------------------------------

/** One run of positions of a geometry: a point, a line or a ring. */
interface Part {
  /** Where the run sits in the geometry's `coordinates`. */
  path: number[];
  /** The positions; a ring is without its closing position. */
  positions: Position[];
  closed: boolean;
  /** Whether the positions are joined into segments (not for points). */
  linear: boolean;
  /** Fewest positions the run keeps. */
  min: number;
}

/** The runs of positions of `geometry`. A geometry collection has none: it can
 * be selected and deleted, but its vertices can't be edited. */
function partsOf(geometry: Geometry): Part[] {
  switch (geometry.type) {
    case 'Point':
      return [
        { path: [], positions: [geometry.coordinates], closed: false, linear: false, min: 1 },
      ];
    case 'MultiPoint':
      return [{ path: [], positions: geometry.coordinates, closed: false, linear: false, min: 1 }];
    case 'LineString':
      return [{ path: [], positions: geometry.coordinates, closed: false, linear: true, min: 2 }];
    case 'MultiLineString':
      return geometry.coordinates.map((positions, i) => ({
        path: [i],
        positions,
        closed: false,
        linear: true,
        min: 2,
      }));
    case 'Polygon':
      return geometry.coordinates.map((ring, i) => ({
        path: [i],
        positions: ring.slice(0, -1),
        closed: true,
        linear: true,
        min: 3,
      }));
    case 'MultiPolygon':
      return geometry.coordinates.flatMap((polygon, p) =>
        polygon.map((ring, i) => ({
          path: [p, i],
          positions: ring.slice(0, -1),
          closed: true,
          linear: true,
          min: 3,
        })),
      );
    default:
      return [];
  }
}

function replaceAt<T>(items: readonly T[], index: number, item: T): T[] {
  return items.map((old, i) => (i === index ? item : old));
}

/** `geometry` with the run `part` replaced by `positions`. */
function withPositions(geometry: Geometry, part: Part, positions: Position[]): Geometry {
  switch (geometry.type) {
    case 'Point':
      return { ...geometry, coordinates: positions[0]! };
    case 'MultiPoint':
    case 'LineString':
      return { ...geometry, coordinates: positions };
    case 'MultiLineString':
      return {
        ...geometry,
        coordinates: replaceAt(geometry.coordinates, part.path[0]!, positions),
      };
    case 'Polygon':
      return {
        ...geometry,
        coordinates: replaceAt(geometry.coordinates, part.path[0]!, closeRing(positions)),
      };
    case 'MultiPolygon': {
      const [p, i] = part.path as [number, number];
      const polygon = replaceAt(geometry.coordinates[p]!, i, closeRing(positions));
      return { ...geometry, coordinates: replaceAt(geometry.coordinates, p, polygon) };
    }
    default:
      return geometry;
  }
}

/** A handle to drag on the selected shape. A vertex moves; dragging a midpoint,
 * which sits between two vertices, adds a vertex there. */
export interface Handle {
  id: string;
  kind: 'vertex' | 'midpoint';
  position: Position;
}

/** The handles of the selected shape, or none. */
export function draftHandles(draft: LayerDraft): Handle[] {
  const geometry = draft.selected == null ? null : draft.features[draft.selected]?.geometry;
  if (draft.tool !== 'select' || !geometry) return [];
  const handles: Handle[] = [];
  partsOf(geometry).forEach(({ positions, closed, linear }, p) => {
    positions.forEach((position, i) => {
      handles.push({ id: `v:${p}:${i}`, kind: 'vertex', position });
    });
    if (!linear) return;
    const segments = closed ? positions.length : positions.length - 1;
    for (let i = 0; i < segments; i++) {
      const [x1, y1] = xy(positions[i]);
      const [x2, y2] = xy(positions[(i + 1) % positions.length]);
      handles.push({
        id: `m:${p}:${i}`,
        kind: 'midpoint',
        position: [(x1 + x2) / 2, (y1 + y2) / 2],
      });
    }
  });
  return handles;
}

/** Applies `edit` to the run of positions a handle belongs to, in the selected
 * shape. `edit` gets a copy of the positions, the run, and the handle's kind
 * (`v` or `m`) and index; it returns the new positions, or null to change nothing. */
function editPart(
  draft: LayerDraft,
  handleId: string,
  edit: (positions: Position[], part: Part, kind: string, index: number) => Position[] | null,
): LayerDraft {
  const [kind = '', partIndex, index] = handleId.split(':');
  const selected = draft.selected;
  const target = selected == null ? undefined : draft.features[selected];
  if (selected == null || !target?.geometry) return draft;
  const part = partsOf(target.geometry)[Number(partIndex)];
  if (!part) return draft;
  const positions = edit([...part.positions], part, kind, Number(index));
  if (!positions) return draft;
  const geometry = withPositions(target.geometry, part, positions);
  return { ...draft, features: replaceAt(draft.features, selected, { ...target, geometry }) };
}

/** Drops a handle at (`lng`, `lat`): a vertex moves there, a midpoint becomes a new vertex. */
export function moveHandle(
  draft: LayerDraft,
  handleId: string,
  lng: number,
  lat: number,
): LayerDraft {
  return editPart(draft, handleId, (positions, _part, kind, index) => {
    if (kind === 'm') {
      positions.splice(index + 1, 0, [lng, lat]);
    } else if (positions[index]) {
      // An altitude, if there is one, stays.
      positions[index] = [lng, lat, ...positions[index].slice(2)];
    } else {
      return null;
    }
    return positions;
  });
}

/** Removes the vertex behind a handle, unless its shape would get too small. */
export function removeVertex(draft: LayerDraft, handleId: string): LayerDraft {
  return editPart(draft, handleId, (positions, part, kind, index) => {
    if (kind !== 'v' || !positions[index] || positions.length <= part.min) return null;
    positions.splice(index, 1);
    return positions;
  });
}

// ---- what to show and save -------------------------------------------------

/** Whether there is anything to save: a shape, or one that can be finished. */
export function hasShapes(draft: LayerDraft): boolean {
  return draft.features.length > 0 || canFinishShape(draft);
}

/** The document to save: every shape, plus the one in progress when it can be
 * finished. */
export function draftDocument(draft: LayerDraft): FeatureCollection {
  return {
    ...draft.editing?.members,
    type: 'FeatureCollection',
    features: finishShape(draft).features,
  };
}

/** What to show on the map: every shape (tagged with its index, to tell which
 * one is clicked), and the shape in progress with a point on each vertex. */
export function draftPreview(
  draft: Pick<LayerDraft, 'tool' | 'features' | 'vertices'>,
): FeatureCollection {
  const { features, vertices, tool } = draft;
  const preview: Feature[] = [];
  features.forEach(({ geometry }, index) => {
    if (geometry) preview.push({ type: 'Feature', properties: { index }, geometry });
  });
  if (isShapeTool(tool) && vertices.length > 0) {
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
