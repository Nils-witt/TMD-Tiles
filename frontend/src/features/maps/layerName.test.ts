import { describe, expect, it } from 'vitest';
import { layerNameError, layerNameFromFile, MAX_LAYER_NAME_LENGTH } from './layerName';

describe('layerNameError', () => {
  it.each([
    ['', 'Enter a name.'],
    [' roads', 'The name can’t start or end with spaces.'],
    ['x'.repeat(MAX_LAYER_NAME_LENGTH + 1), 'The name can have at most 64 characters.'],
    ['..', '“..” is not allowed as a name.'],
    ['a/b', 'The name can’t contain “/”.'],
    ['a\u0007b', 'The name can’t contain control characters.'],
  ])('refuses %j', (name, want) => {
    expect(layerNameError(name)).toBe(want);
  });

  it('counts characters, not UTF-16 units, as the server does', () => {
    expect(layerNameError('🚧'.repeat(MAX_LAYER_NAME_LENGTH))).toBeNull();
  });
});

describe('layerNameFromFile', () => {
  it('drops the extension and replaces what a name may not contain', () => {
    expect(layerNameFromFile('roads/2026.geojson')).toBe('roads-2026');
  });
});
