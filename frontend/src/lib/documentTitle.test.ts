import { describe, expect, it } from 'vitest';
import { documentTitle } from './documentTitle';

describe('documentTitle', () => {
  it.each([
    ['/ui/maps', 'Maps - Tiles - TMD'],
    ['/ui/maps/', 'Maps - Tiles - TMD'],
    ['/ui/maps/0b6f1c3e-1d2a-4f5b-9c8d-7e6f5a4b3c2d', 'Map - Tiles - TMD'],
    ['/ui/audit', 'Audit log - Tiles - TMD'],
    ['/ui/login', 'Login - Tiles - TMD'],
    ['/ui', 'Tiles - TMD'],
    ['/ui/unknown', 'Tiles - TMD'],
  ])('titles %s', (path, title) => {
    expect(documentTitle(path)).toBe(title);
  });
});
