import { parse, stringify } from 'csv/browser/esm/sync';
import type { TFunction } from 'i18next';
import type { GeoObject } from '../../api/types.ts';

/** CSV columns in export order; the header names are the GeoObject field names. */
const COLUMNS = [
  'uuid',
  'name',
  'externalId',
  'latitude',
  'longitude',
  'street',
  'housenumber',
  'postcode',
  'city',
  'cityDistrict',
] as const;
type Column = (typeof COLUMNS)[number];

const REQUIRED_COLUMNS: Column[] = ['name', 'latitude', 'longitude'];
const OPTIONAL_TEXT_COLUMNS = [
  'externalId',
  'street',
  'housenumber',
  'postcode',
  'city',
  'cityDistrict',
] as const;

/** Header spellings accepted on import, keyed by the header lower-cased with
 * everything but letters and digits removed. */
const COLUMN_ALIASES: Record<string, Column> = {
  uuid: 'uuid',
  name: 'name',
  externalid: 'externalId',
  latitude: 'latitude',
  lat: 'latitude',
  longitude: 'longitude',
  lon: 'longitude',
  lng: 'longitude',
  street: 'street',
  housenumber: 'housenumber',
  houseno: 'housenumber',
  postcode: 'postcode',
  zip: 'postcode',
  plz: 'postcode',
  city: 'city',
  citydistrict: 'cityDistrict',
  district: 'cityDistrict',
};

// ---- export ----------------------------------------------------------------

/** RFC 4180 CSV with a UTF-8 BOM, so spreadsheets read umlauts correctly. */
export function geoObjectsToCsv(objects: readonly GeoObject[]): string {
  return stringify(objects as GeoObject[], {
    header: true,
    columns: [...COLUMNS],
    bom: true,
    record_delimiter: 'windows',
    // Also quote `;` and bare newlines, so the file survives `,` and `;` spreadsheets.
    quoted_match: /[;\r\n]/,
  });
}

// ---- import ----------------------------------------------------------------

/** One row to write: an update if `uuid` is set, a create otherwise. */
export interface GeoObjectImportItem {
  uuid?: string;
  /** Only the fields whose column the file has, so an update leaves the rest alone. */
  fields: Partial<GeoObject>;
}

export interface GeoObjectImportPlan {
  items: GeoObjectImportItem[];
  errors: { line: number; message: string }[];
  ignoredColumns: string[];
  /** Set when the file can't be imported at all. */
  fatal?: string;
}

/** Reads `text` with each of the usual delimiters and keeps the one that splits
 * the header line into the most columns. */
function detectDelimiter(text: string): string {
  const candidates = [',', ';', '\t'];
  const widths = candidates.map((delimiter) => {
    try {
      const [header] = parse(text, { delimiter, bom: true, to_line: 1, relax_column_count: true });
      return (header as string[] | undefined)?.length ?? 0;
    } catch {
      return 0;
    }
  });
  return candidates[widths.indexOf(Math.max(...widths))]!;
}

/** A coordinate cell: undefined when empty or not a number. Accepts `52,5` as well as `52.5`. */
function parseNumber(value: string): number | undefined {
  const text = value.trim();
  if (text === '') return undefined;
  const n = Number(/^-?\d+,\d+$/.test(text) ? text.replace(',', '.') : text);
  return Number.isFinite(n) ? n : undefined;
}

/** Parses an exported (or hand-made) CSV into rows to write. `existingUuids`
 * decides which rows update an existing object and which create a new one. */
export function parseGeoObjectsCsv(
  text: string,
  existingUuids: ReadonlySet<string>,
  t: TFunction,
): GeoObjectImportPlan {
  const plan: GeoObjectImportPlan = { items: [], errors: [], ignoredColumns: [] };

  const headerCells: string[] = [];
  const present = new Set<Column>();
  let records: { record: Partial<Record<Column, string>>; info: { lines: number } }[];
  try {
    records = parse(text, {
      delimiter: detectDelimiter(text),
      bom: true,
      trim: true,
      skip_empty_lines: true,
      relax_column_count: true,
      info: true,
      // Maps each header cell to its column; undefined skips the cell.
      columns: (header: string[]) => {
        headerCells.push(...header);
        return header.map((cell, index) => {
          const column = COLUMN_ALIASES[cell.toLowerCase().replace(/[^a-z0-9]/g, '')];
          if (!column || present.has(column)) {
            plan.ignoredColumns.push(cell || `#${index + 1}`);
            return undefined;
          }
          present.add(column);
          return column;
        });
      },
    });
  } catch (err) {
    plan.fatal = err instanceof Error ? err.message : String(err);
    return plan;
  }
  if (headerCells.length === 0) {
    plan.fatal = t('csvImport.fileEmpty');
    return plan;
  }

  const missing = REQUIRED_COLUMNS.filter((column) => !present.has(column));
  if (missing.length > 0) {
    plan.fatal = t('csvImport.missingColumns', {
      count: missing.length,
      columns: missing.join(', '),
    });
    return plan;
  }

  const seenUuids = new Set<string>();
  for (const { record, info } of records) {
    const line = info.lines;
    const cell = (column: Column) => (record[column] ?? '').trim();
    const name = cell('name');
    const latitude = parseNumber(cell('latitude'));
    const longitude = parseNumber(cell('longitude'));
    const uuid = cell('uuid').toLowerCase();

    let problem: string | undefined;
    if (!name) problem = t('csvImport.nameEmpty');
    else if (latitude === undefined || latitude < -90 || latitude > 90)
      problem = t('geoObjectDialog.latitudeError');
    else if (longitude === undefined || longitude < -180 || longitude > 180)
      problem = t('geoObjectDialog.longitudeError');
    else if (uuid && seenUuids.has(uuid)) problem = t('csvImport.duplicateUuid', { uuid });
    if (problem !== undefined) {
      plan.errors.push({ line, message: problem });
      continue;
    }
    if (uuid) seenUuids.add(uuid);

    const fields: Partial<GeoObject> = { name, latitude, longitude };
    for (const column of OPTIONAL_TEXT_COLUMNS) {
      if (present.has(column)) fields[column] = cell(column);
    }
    plan.items.push({ uuid: uuid && existingUuids.has(uuid) ? uuid : undefined, fields });
  }
  return plan;
}
