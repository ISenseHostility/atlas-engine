import { describe, expect, it } from 'vitest';
import type { ExploreStats } from './api/client';
import { describeStats, matches, NO_FILTERS } from './explorer';

const world: ExploreStats = { landPct: 29.6, continents: 2, islands: 40, largestPct: 61, inlandSeas: 1, mountainPct: 12.34 };

describe('the seed explorer', () => {
  it('filters worlds by their sums', () => {
    expect(matches(world, NO_FILTERS)).toBe(true);
    expect(matches(world, { ...NO_FILTERS, continents: 'few' })).toBe(true);
    expect(matches(world, { ...NO_FILTERS, continents: 'one' })).toBe(false);
    expect(matches(world, { ...NO_FILTERS, islands: 'many', seas: 'some', mountains: 'rugged' })).toBe(true);
    expect(matches(world, { ...NO_FILTERS, seas: 'none' })).toBe(false);
    expect(matches(world, { ...NO_FILTERS, mountains: 'gentle' })).toBe(false);
  });

  it('describes a world', () => {
    expect(describeStats(world)).toEqual(['30% land · 2 continents', '40 islands · 1 inland sea', '12.3% of the land above 1,500 m · the largest landmass holds 61%']);
    expect(describeStats({ ...world, continents: 1, islands: 1, inlandSeas: 0 })[1]).toBe('1 island · no inland sea');
  });
});
