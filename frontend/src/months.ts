// The twelve months of the final climate: which layer holds a month, which
// half-year it belongs to, where the star stands in it, and what the scrubber
// says. Free of rendering, so it can be tested.
//
// A month is counted from 0 here and from 1 on screen and in layer names.
// Month 1 starts at the northern spring equinox.

import { rainText } from './units';

export const MONTHS = 12;

/** The picked month while the world on screen has months; null otherwise, or when none is picked. */
export function monthShown(picked: number | null, months: number | undefined): number | null {
  if (picked === null || months !== MONTHS) return null;
  return Number.isInteger(picked) && picked >= 0 && picked < MONTHS ? picked : null;
}

/** The half-year a month belongs to: months 2 to 7 are "A", the north's summer. */
export function monthSeason(month: number): 'A' | 'B' {
  return month >= 1 && month <= 6 ? 'A' : 'B';
}

/** The name of a month's layer: "temperature04", "precipitation12". */
export function monthLayer(base: 'temperature' | 'precipitation', month: number): string {
  return `${base}${String(month + 1).padStart(2, '0')}`;
}

/**
 * The planet's longitude from the northern spring equinox at a time of year
 * (0 at the equinox, 1 a year on), on an orbit of eccentricity e with
 * perihelion at longitude peri (radians): Kepler's equation, as the climate
 * stage solves it. A circle gives 2π·year.
 */
export function orbitLongitude(year: number, e = 0, peri = 0): number {
  if (!(e > 0)) return 2 * Math.PI * year;
  const e0 = 2 * Math.atan(Math.sqrt((1 - e) / (1 + e)) * Math.tan(-peri / 2));
  const m = e0 - e * Math.sin(e0) + 2 * Math.PI * year;
  let ea = e > 0.8 ? Math.PI : m;
  for (let i = 0; i < 30; i++) {
    const d = (ea - e * Math.sin(ea) - m) / (1 - e * Math.cos(ea));
    ea -= d;
    if (Math.abs(d) < 1e-12) break;
  }
  const nu = 2 * Math.atan2(Math.sqrt(1 + e) * Math.sin(ea / 2), Math.sqrt(1 - e) * Math.cos(ea / 2));
  const lon = (nu + peri) % (2 * Math.PI);
  return lon < 0 ? lon + 2 * Math.PI : lon;
}

/** The star's declination in the middle of a month, in radians. tilt is the axial tilt in radians; e and peri the orbit's eccentricity and perihelion (radians). */
export function monthDeclination(tilt: number, month: number, e = 0, peri = 0): number {
  return Math.asin(Math.sin(tilt) * Math.sin(orbitLongitude((month + 0.5) / MONTHS, e, peri)));
}

/** What the scrubber says under its thumb: "Whole year", "Month 4 · north summer". */
export function monthCaption(month: number | null): string {
  if (month === null) return 'Whole year';
  return `Month ${month + 1} · north ${monthSeason(month) === 'A' ? 'summer' : 'winter'}`;
}

/** The scrubber has 13 stops: 0 is the whole year, 1 to 12 the months. */
export const monthStop = (month: number | null): number => (month === null ? 0 : month + 1);
export const stopMonth = (stop: number): number | null => (stop >= 1 && stop <= MONTHS ? Math.round(stop) - 1 : null);

/** Rain per month is drawn on the yearly colour scale: twelve times the month's figure. */
export const MONTH_RAIN_SCALE = 12;

/** The labels under the rain ramp for one month: the yearly scale's 0, 1,000 and 4,000 mm, a twelfth each. */
export const monthRainLabels = (): string[] => ['none', rainText(Math.round(1000 / MONTH_RAIN_SCALE)), rainText(Math.round(4000 / MONTH_RAIN_SCALE))];
