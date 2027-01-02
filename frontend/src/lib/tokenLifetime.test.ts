import { describe, expect, it } from 'vitest';
import { allowedLifetimes, lifetimeLabel, TOKEN_LIFETIMES } from './tokenLifetime';

const DAY = 86400;

describe('allowedLifetimes', () => {
  it('offers everything without a limit', () => {
    expect(allowedLifetimes(TOKEN_LIFETIMES, null)).toEqual([30, 90, 365, 0]);
  });

  it('leaves the maximum itself to the server', () => {
    expect(allowedLifetimes(TOKEN_LIFETIMES, 365 * DAY)).toEqual([30, 90, 0]);
    expect(allowedLifetimes(TOKEN_LIFETIMES, DAY)).toEqual([0]);
  });
});

describe('lifetimeLabel', () => {
  it('names the maximum', () => {
    expect(lifetimeLabel(0, null)).toBe('Never');
    expect(lifetimeLabel(0, 365 * DAY)).toBe('In 365 days (maximum)');
    expect(lifetimeLabel(0, 2 * 3600)).toBe('In 2 hours (maximum)');
    expect(lifetimeLabel(30, 365 * DAY)).toBe('In 30 days');
  });
});
