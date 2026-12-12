// The moons and the calendar: how the planet's people count time, and how
// high its tides run. Free of rendering, so it can be tested.

import { metresText } from './units';
import type { Calendar } from './api/client';
import { listNames } from './countries';
import { eclipsesAYear } from './eclipses';

/** Earth's tides beside its Moon's alone: the Moon and the Sun together. */
export const EARTH_TIDE = 1.46;

/** A count of days or hours without a trailing ".0": "29.5", "30". */
export const trimNumber = (v: number, digits = 1): string => v.toFixed(digits).replace(/\.?0+$/, '');

/** How the tides compare with Earth's, in a word. */
export function tideWord(tide: number): string {
  const r = tide / EARTH_TIDE;
  if (r < 0.5) return 'slight';
  if (r < 0.8) return 'gentle';
  if (r < 1.3) return 'like Earth’s';
  if (r < 2.5) return 'strong';
  return 'fierce';
}

/** "4.2 m": a tidal range, from low water to high. */
export const tideText = (metres: number): string => metresText(metres, true);

/** The calendar in a few plain lines: the day and the year, the moons, the months, the tides. */
export function calendarLines(c: Calendar): string[] {
  const lines = [`Day of ${trimNumber(c.dayHours)} hours · year of ${trimNumber(c.yearDays, c.yearDays >= 100 ? 0 : 1)} days`];
  const rounds = c.moons.map((m) => trimNumber(m.days));
  if (rounds.length === 0) lines.push('No moon: the year is counted in twelve parts');
  else if (rounds.length === 1) lines.push(`One moon, ${rounds[0]} days round`);
  else lines.push(`${rounds.length} moons, ${listNames(rounds)} days round`);
  const over = c.oddDays >= 0.5 ? ` and ${trimNumber(c.oddDays, 0)} ${Math.round(c.oddDays) === 1 ? 'day' : 'days'} over` : '';
  lines.push(`${c.months} ${c.months === 1 ? 'month' : 'months'} of ${trimNumber(c.monthDays)} days${over}`);
  lines.push(`Tides ${tideWord(c.tide)}: ${trimNumber(c.tide / EARTH_TIDE, 1)}× Earth’s`);
  if (c.moons.length > 0) {
    const rate = eclipsesAYear(c);
    const count = (v: number) => trimNumber(v, v >= 10 ? 0 : 1);
    lines.push(`Eclipses: about ${count(rate.star)} of the star and ${count(rate.moon)} of the ${c.moons.length === 1 ? 'moon' : 'moons'} a year`);
  }
  return lines;
}

/** One line for the step's card: "1 moon · month of 29.5 days". */
export function skySummary(moons: number, monthDays: number): string {
  if (!(moons > 0)) return 'No moon';
  return `${moons} ${moons === 1 ? 'moon' : 'moons'} · month of ${trimNumber(monthDays)} days`;
}

/** Where in the year a day falls: its month (from 0) and its day in it (from 1); month -1 for the days left over at the year's end. */
export function dateOf(c: Pick<Calendar, 'months' | 'monthDays' | 'yearDays'>, dayOfYear: number): { month: number; day: number } {
  const day = ((dayOfYear % c.yearDays) + c.yearDays) % c.yearDays;
  const month = Math.floor(day / c.monthDays);
  if (month >= c.months) return { month: -1, day: Math.floor(day - c.months * c.monthDays) + 1 };
  return { month, day: Math.floor(day - month * c.monthDays) + 1 };
}
