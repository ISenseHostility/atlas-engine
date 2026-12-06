// The seed explorer's sums and filters, free of the page so they can be tested.

import type { ExploreStats } from './api/client';
import { heightText } from './units';

export type ContinentsFilter = 'any' | 'one' | 'few' | 'many';
export type IslandsFilter = 'any' | 'few' | 'many';
export type SeasFilter = 'any' | 'some' | 'none';
export type MountainsFilter = 'any' | 'gentle' | 'rugged';

export interface ExploreFilters {
  continents: ContinentsFilter;
  islands: IslandsFilter;
  seas: SeasFilter;
  mountains: MountainsFilter;
}

export const NO_FILTERS: ExploreFilters = { continents: 'any', islands: 'any', seas: 'any', mountains: 'any' };

/** Where the filters draw their lines. */
export const ISLANDS_FEW = 5;
export const ISLANDS_MANY = 12;
export const GENTLE_PCT = 4;
export const RUGGED_PCT = 6.5;

/** Whether a world's sums pass the filters. */
export function matches(st: ExploreStats, f: ExploreFilters): boolean {
  const continents =
    f.continents === 'any' ||
    (f.continents === 'one' && st.continents === 1) ||
    (f.continents === 'few' && st.continents >= 2 && st.continents <= 3) ||
    (f.continents === 'many' && st.continents >= 4);
  const islands = f.islands === 'any' || (f.islands === 'few' && st.islands < ISLANDS_FEW) || (f.islands === 'many' && st.islands >= ISLANDS_MANY);
  const seas = f.seas === 'any' || (f.seas === 'some' && st.inlandSeas > 0) || (f.seas === 'none' && st.inlandSeas === 0);
  const mountains = f.mountains === 'any' || (f.mountains === 'gentle' && st.mountainPct < GENTLE_PCT) || (f.mountains === 'rugged' && st.mountainPct >= RUGGED_PCT);
  return continents && islands && seas && mountains;
}

const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** A world's sums in a few words, for its card. */
export function describeStats(st: ExploreStats): string[] {
  return [
    `${st.landPct.toFixed(0)}% land · ${count(st.continents, 'continent', 'continents')}`,
    `${count(st.islands, 'island', 'islands')} · ${st.inlandSeas ? count(st.inlandSeas, 'inland sea', 'inland seas') : 'no inland sea'}`,
    `${st.mountainPct.toFixed(1)}% of the land above ${heightText(1500)} · the largest landmass holds ${st.largestPct.toFixed(0)}%`,
  ];
}
