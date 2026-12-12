// The races of a world's peoples: what manner of people a culture is, and
// what there is to say of them. The server shares the races out; this file
// only says them. Free of rendering, so it can be tested.

import type { Peoples, Race, RaceShare } from './api/client';

const upper = (s: string): string => s.replace(/^./, (c) => c.toUpperCase());

/** Whether the world has peoples other than humans: only then is a culture's race worth saying. */
export const manyRaces = (peoples: Peoples | null | undefined): boolean => (peoples?.races.length ?? 0) > 1;

/** The race of a culture; undefined where the server has not said, and in a world of humans alone. */
export function raceOf(peoples: Peoples | null | undefined, culture: number): Race | undefined {
  if (!peoples || !manyRaces(peoples)) return undefined;
  const key = peoples.peoples.find((p) => p.culture === culture)?.race;
  return peoples.races.find((r) => r.key === key);
}

/** A race as a heading has it: "Dwarves". */
export const raceTitle = (race: Race): string => upper(race.plural);

/** All there is to say of a race in a line, for a tooltip. */
export const raceLine = (race: Race): string =>
  `${upper(race.stature)} · a long life is ${race.years} years · they live in ${race.homes} · ${race.known}` +
  (race.made && race.cradle ? ` · a people of this world alone, who arose in ${race.cradle}. ${[...(race.adaptations ?? []), race.senses, race.diet, race.breeding].filter(Boolean).join(' ')}` : '');

/** A culture's name with its race: "Veshari (dwarves)"; the bare name where the race is not known or all are human. */
export const withRace = (name: string, race: Race | undefined): string => (race ? `${name} (${race.plural})` : name);

/** The races of a country's people, the most numerous first; [] where the server has not counted them. */
export const mixOf = (peoples: Peoples | null | undefined, country: number): RaceShare[] => peoples?.countries?.find((c) => c.country === country)?.races ?? [];

/** A country's races with their shares: "Humans 62%, dwarves 30%, elves 8%". Races under a twentieth are left out. */
export function mixText(peoples: Peoples | null | undefined, mix: RaceShare[]): string {
  const parts = mix
    .filter((s) => s.pct >= 5)
    .map((s) => `${peoples?.races.find((r) => r.key === s.race)?.plural ?? s.race} ${Math.round(s.pct)}%`);
  return upper(parts.join(', '));
}

/**
 * The row of a country's card that says what its people are, with what a
 * tooltip says of them; null in a world of humans. A country whose second
 * race is a tenth of its people or more is told as mixed.
 */
export function raceFact(peoples: Peoples | null | undefined, culture: number, country = 0): [string, string, string] | null {
  const race = raceOf(peoples, culture);
  if (!race) return null;
  const mix = mixOf(peoples, country);
  if (manyRaces(peoples) && mix.length > 1 && mix[1].pct >= 10) {
    return ['Races', mixText(peoples, mix), `Its own people are ${race.plural}: ${raceLine(race)}. The land of a people does not end at a border, so others live under its rule.`];
  }
  return ['Race', raceTitle(race), raceLine(race)];
}

/** The races of a world and how many cultures each has, the most first and the humans first among equals: "humans (5), catfolk (2), elves (1)". */
export function racesText(peoples: Peoples | null | undefined): string {
  if (!peoples) return '';
  const count = (key: string) => peoples.peoples.filter((p) => p.race === key).length;
  return peoples.races
    .map((r, i) => ({ r, i, n: count(r.key) }))
    .filter((x) => x.n > 0)
    .sort((a, b) => b.n - a.n || a.i - b.i)
    .map((x) => `${x.r.plural} (${x.n})`)
    .join(', ');
}
