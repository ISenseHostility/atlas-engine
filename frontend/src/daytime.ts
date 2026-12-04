// The time of day. With the night side on, a clock says what hour it is on
// the meridian of longitude 0, and from that where the star stands and what
// hour it is anywhere else. A day is a fraction, 0 at midnight and 0.5 at
// noon; the planet's own day length turns it into hours. Free of rendering.

const TAU = 2 * Math.PI;

/** The clock's stops: quarter hours of a day of twenty-four. */
export const CLOCK_STEPS = 96;
/** How long one day takes while the clock plays, in seconds. */
export const SECONDS_PER_DAY = 48;

/** A time of day brought into 0…1. */
export const wrapDay = (t: number): number => ((t % 1) + 1) % 1;

const wrapLon = (lon: number): number => ((((lon + Math.PI) % TAU) + TAU) % TAU) - Math.PI;

/** The longitude the star stands over, in radians, when the clock at longitude 0 reads this. */
export const sunLongitude = (clock: number): number => wrapLon((0.5 - wrapDay(clock)) * TAU);

/** What the clock at longitude 0 reads when the star stands over this longitude. */
export const clockOfSun = (sunLon: number): number => wrapDay(0.5 - sunLon / TAU);

/** The time of day at a longitude, given where the star stands. Radians. */
export const localTime = (sunLon: number, lon: number): number => wrapDay(0.5 + wrapLon(lon - sunLon) / TAU);

/** How high the star stands over a place, in radians; below zero it is under the horizon. */
export function sunAltitude(lat: number, declination: number, local: number): number {
  const hourAngle = (local - 0.5) * TAU;
  return Math.asin(Math.max(-1, Math.min(1, Math.sin(lat) * Math.sin(declination) + Math.cos(lat) * Math.cos(declination) * Math.cos(hourAngle))));
}

/** The part of the day in a word: day, night, or the twilight between them (the star less than 6° under the horizon). */
export function dayPart(altitude: number, local: number): 'day' | 'night' | 'dawn' | 'dusk' {
  if (altitude > 0) return 'day';
  if (altitude < (-6 * Math.PI) / 180) return 'night';
  return local < 0.5 ? 'dawn' : 'dusk';
}

/** A time of day on a clock of the planet's own hours: "14:30"; a day of 30 hours runs to 29:59. */
export function clockText(time: number, dayHours: number): string {
  const hours = dayHours > 0 ? dayHours : 24;
  const all = Math.round(hours * 60);
  const minutes = Math.round(wrapDay(time) * all) % all;
  return `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`;
}

/** The readout's line for a place: "14:30 · day", with the length of the day where it is not 24 hours. Radians. */
export function localTimeText(sunLon: number, declination: number, lon: number, lat: number, dayHours: number): string {
  const local = localTime(sunLon, lon);
  const part = dayPart(sunAltitude(lat, declination, local), local);
  const day = Math.abs(dayHours - 24) < 0.01 ? '' : ` of ${Math.round(dayHours * 10) / 10} h`;
  return `${clockText(local, dayHours)}${day} · ${part}`;
}

/** The clock moved on by some milliseconds of play. */
export const advance = (clock: number, ms: number): number => wrapDay(clock + ms / 1000 / SECONDS_PER_DAY);

/**
 * How brightly a country's lamps burn for its wealth, an index with the
 * world's mean at 100: the poorest keep four lamps in ten lit, the richest
 * burn half as bright again. A country nothing is known of burns as the mean.
 */
export function lampFactor(wealth: number | undefined): number {
  if (!(wealth !== undefined && wealth > 0)) return 1;
  return Math.min(1.5, Math.max(0.4, Math.sqrt(wealth / 100)));
}
