import { describe, expect, it } from 'vitest';
import type { GeoObject } from '../../api/types';
import { geoObjectsToCsv, parseGeoObjectsCsv } from './geoObjectsCsv';

const NONE = new Set<string>();

describe('parseGeoObjectsCsv', () => {
  it('names the one missing column', () => {
    expect(parseGeoObjectsCsv('name;lat\nA;52', NONE).fatal).toBe(
      'Missing required column: longitude.',
    );
  });

  it('names every missing column', () => {
    expect(parseGeoObjectsCsv('name\nA', NONE).fatal).toBe(
      'Missing required columns: latitude, longitude.',
    );
  });

  it('refuses an empty file', () => {
    expect(parseGeoObjectsCsv('', NONE).fatal).toBe('The file is empty.');
  });

  it('reports bad rows by line and imports the rest', () => {
    const csv = [
      'uuid,name,latitude,longitude,colour',
      'a1,Gate,52.5,13.4,red',
      ',,52.5,13.4,',
      ',Tower,95,13.4,',
      'A1,Gate again,52.5,13.4,',
    ].join('\n');

    const plan = parseGeoObjectsCsv(csv, new Set(['a1']));

    expect(plan.fatal).toBeUndefined();
    expect(plan.ignoredColumns).toEqual(['colour']);
    expect(plan.errors).toEqual([
      { line: 3, message: 'Name is empty.' },
      { line: 4, message: 'Latitude must be a number between -90 and 90.' },
      { line: 5, message: 'Duplicate uuid a1.' },
    ]);
    expect(plan.items).toEqual([
      { uuid: 'a1', fields: { name: 'Gate', latitude: 52.5, longitude: 13.4 } },
    ]);
  });

  it('reads what it exports, with decimal commas and semicolons', () => {
    const objects = [
      { uuid: 'u1', name: 'Hall; east', latitude: 50.1, longitude: 7.2, city: 'Bonn' },
    ] as GeoObject[];
    expect(parseGeoObjectsCsv(geoObjectsToCsv(objects), new Set(['u1'])).items).toEqual([
      {
        uuid: 'u1',
        fields: {
          name: 'Hall; east',
          latitude: 50.1,
          longitude: 7.2,
          externalId: '',
          street: '',
          housenumber: '',
          postcode: '',
          city: 'Bonn',
          cityDistrict: '',
        },
      },
    ]);
    expect(parseGeoObjectsCsv('name;lat;lon\nA;52,5;13,25', NONE).items).toEqual([
      { fields: { name: 'A', latitude: 52.5, longitude: 13.25 }, uuid: undefined },
    ]);
  });
});
