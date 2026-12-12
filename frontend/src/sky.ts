// The night sky of a world: which towns a chart can be drawn over, what the
// clock of a town reads, and what a people calls what it sees. The server
// has the stars and draws the chart; this file works out what to ask it
// for. Free of the DOM, so it can be tested.

import type { Calendar, CityRow, CountryRow, SkyLore } from './api/client';
import { dateOf } from './calendar';
import { clockText, wrapDay } from './daytime';

/** A town a chart can be drawn over. */
export interface SkyTown {
  name: string;
  /** Degrees. */
  lon: number;
  lat: number;
  /** The country it lies in, and the culture of that country: whose names the chart shows first. */
  country: number;
  culture: number;
  capital: boolean;
  population: number;
}

/** Every town of a world, the capitals first and the largest first among each. */
export function skyTowns(countries: CountryRow[] = [], cities: CityRow[] = []): SkyTown[] {
  const cultureOf = new Map(countries.map((c) => [c.id, c.culture]));
  const out: SkyTown[] = countries.map((c) => ({ name: c.capital, lon: c.lon, lat: c.lat, country: c.id, culture: c.culture, capital: true, population: c.capitalPopulation }));
  out.sort((a, b) => b.population - a.population);
  const rest = cities.map((c) => ({ name: c.name, lon: c.lon, lat: c.lat, country: c.country, culture: cultureOf.get(c.country) ?? 0, capital: false, population: c.population }));
  rest.sort((a, b) => b.population - a.population);
  return [...out, ...rest];
}

/** The town of a name, however it is cased; undefined for none. */
export function skyTownNamed(towns: SkyTown[], name: string): SkyTown | undefined {
  const want = name.trim().toLowerCase();
  return want ? towns.find((t) => t.name.toLowerCase() === want) : undefined;
}

/** The hour at a town by its own star, as a share of the day, when the clock at longitude 0 reads this. Degrees. */
export const townTime = (clock: number, lonDeg: number): number => wrapDay(clock + lonDeg / 360);

/** The number of quarter hours in a day on the hour slider. */
export const SKY_HOUR_STEPS = 96;

/**
 * A day of the chart in words: "Day 141 · month 5, day 23 · year 2". Days
 * are counted from a spring equinox of the north; the first is day 1.
 */
export function skyDayText(calendar: Pick<Calendar, 'months' | 'monthDays' | 'yearDays'> | undefined, day: number): string {
  const whole = Math.max(0, Math.floor(day));
  if (!calendar || !(calendar.yearDays > 0)) return `Day ${whole + 1}`;
  const year = Math.floor(whole / calendar.yearDays);
  const inYear = whole - year * calendar.yearDays;
  const date = dateOf(calendar, inYear);
  const when = date.month < 0 ? `day ${date.day} of the days left over` : `month ${date.month + 1}, day ${date.day}`;
  return `Day ${Math.floor(inYear) + 1} of the year · ${when}${year > 0 ? ` · year ${year + 1}` : ''}`;
}

/** The hour of a chart on the planet's own clock: "22:30". */
export const skyHourText = (time: number, calendar: Pick<Calendar, 'dayHours'> | undefined): string => clockText(time, calendar?.dayHours ?? 24);

/** What a people makes of the sky, a line each: its figures, the band and the star it steers by. */
export function skyLoreLines(lore: SkyLore | undefined): { head: string; text: string }[] {
  if (!lore) return [];
  const lines: { head: string; text: string }[] = [];
  const road = lore.figures.filter((f) => f.road);
  const rest = lore.figures.filter((f) => !f.road);
  const say = (list: SkyLore['figures']) => list.map((f) => `${f.name} (${f.meaning})`).join(', ');
  if (road.length) lines.push({ head: 'On the star’s road', text: say(road) });
  if (rest.length) lines.push({ head: road.length ? 'The other figures' : 'Figures', text: say(rest) });
  if (lore.bright.length) lines.push({ head: 'Bright stars', text: lore.bright.map((s) => `${s.name} (${s.meaning})`).join(', ') });
  lines.push({ head: 'The pale band', text: `${lore.band} (${lore.bandMeaning})` });
  lines.push({ head: 'The star that does not move', text: lore.pole ? `${lore.pole.name} (${lore.pole.meaning})` : 'No bright star marks the pole of their sky' });
  return lines;
}

/** The name of a chart's file: "kel-sky-day-141.svg". */
export function skyFileName(town: string, day: number): string {
  const slug =
    town
      .normalize('NFD')
      .replace(/[̀-ͯ]/g, '')
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '') || 'town';
  return `${slug}-sky-day-${Math.floor(day) + 1}.svg`;
}
