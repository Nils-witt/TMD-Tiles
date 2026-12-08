import { afterEach, describe, expect, it, vi } from 'vitest';
import { isUuidV7, uuidv7 } from './uuid';

describe('uuidv7', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('makes ids the server accepts', () => {
    for (let i = 0; i < 100; i++) expect(isUuidV7(uuidv7())).toBe(true);
  });

  it('starts with the time in milliseconds', () => {
    vi.useFakeTimers({ now: 0x0123_4567_89ab });
    expect(uuidv7().slice(0, 13)).toBe('01234567-89ab');
  });
});

describe('isUuidV7', () => {
  it.each([
    ['a v7 id', '01936f4e-8a2b-7c3d-9e4f-0123456789ab', true],
    ['surrounding blanks', ' 01936f4e-8a2b-7c3d-9e4f-0123456789ab ', true],
    ['a v4 id', '01936f4e-8a2b-4c3d-9e4f-0123456789ab', false],
    ['the wrong variant', '01936f4e-8a2b-7c3d-1e4f-0123456789ab', false],
    ['no id at all', 'not-a-uuid', false],
  ])('%s', (_, id, want) => {
    expect(isUuidV7(id)).toBe(want);
  });
});
