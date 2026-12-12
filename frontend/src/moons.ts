// The moons on the clock: what phase each is in, where it stands in the
// sky, and how high the water stands at a harbour by the hour. Time is
// counted in the planet's own days from the clock's day 0: a whole number
// for the day, and the clock at longitude 0 for the part of it. Free of
// rendering, so it can be tested.

import { metresText } from './units';
import type { Calendar } from './api/client';
import { clockText, sunLongitude, wrapDay } from './daytime';

const TAU = 2 * Math.PI;
const RAD = Math.PI / 180;

/** The star's tide beside that of Earth's Moon, as the server counts it. */
export const STAR_TIDE = 0.46;
/** Where each moon is in its round on day 0, as a share of the round. */
const START = [0.12, 0.47, 0.81];
/**
 * How far each moon strays north and south of the plane the planet goes
 * round its star in, in radians; and how many years the two places where
 * its round crosses that plane take to drift once round the sky.
 */
const STRAY = [5 * RAD, 9 * RAD, 3 * RAD];
const NODE_YEARS = [18.6, 11.3, 6.7];
/** How far out each moon is drawn, in radii of the planet, and how large its heaviest is. */
const DRAWN_AT = [2.15, 2.9, 1.7];
const DRAWN_SIZE = 0.075;

export const MOON_NAMES = ['First moon', 'Second moon', 'Third moon'];

const frac = (v: number): number => ((v % 1) + 1) % 1;
const wrapLon = (lon: number): number => ((((lon + Math.PI) % TAU) + TAU) % TAU) - Math.PI;

/** The clock's time in days: the day and the hour at longitude 0. */
export const clockTime = (day: number, clock: number): number => Math.round(day) + wrapDay(clock);

/** Where moon k is in its round on day 0, as a share of the round. */
export const phaseStart = (k: number): number => START[k % START.length];

/** The moons and, where it is known, the length of the year in days. */
type Sky = Pick<Calendar, 'moons'> & { yearDays?: number };

/**
 * How far moon k stands north of the plane the planet goes round its star
 * in, in radians. It crosses that plane twice a round, and the crossings
 * drift slowly backward round the sky, so a new or a full moon falls on one
 * only now and then: that is when there is an eclipse (eclipses.ts).
 */
export function moonOff(calendar: Sky | undefined, k: number, time: number): number {
  const m = calendar?.moons[k];
  if (!m) return 0;
  const year = calendar.yearDays && calendar.yearDays > 0 ? calendar.yearDays : 360;
  const n = k % STRAY.length;
  return STRAY[n] * Math.sin(TAU * (moonPhase(m.days, k, time) + time / year + time / (NODE_YEARS[n] * year) + n / 3));
}

/** A moon's phase: 0 new, 0.25 the first quarter, 0.5 full, 0.75 the last quarter. */
export function moonPhase(roundDays: number, k: number, time: number): number {
  if (!(roundDays > 0)) return 0;
  return frac(time / roundDays + START[k % START.length]);
}

/** How much of the moon's face is lit, 0 to 1. */
export const litShare = (phase: number): number => (1 - Math.cos(TAU * phase)) / 2;

/** A phase in words. */
export function phaseName(phase: number): string {
  const p = frac(phase);
  if (p < 0.03 || p >= 0.97) return 'new';
  if (p < 0.22) return 'waxing crescent';
  if (p < 0.28) return 'first quarter';
  if (p < 0.47) return 'waxing gibbous';
  if (p < 0.53) return 'full';
  if (p < 0.72) return 'waning gibbous';
  if (p < 0.78) return 'last quarter';
  return 'waning crescent';
}

/** One moon as it stands at a time. */
export interface MoonNow {
  k: number;
  name: string;
  /** Days round. */
  days: number;
  phase: number;
  lit: number;
  /** The place it stands straight over, in radians. */
  lon: number;
  lat: number;
  /** How far it stands north of the plane the planet goes round its star in, in radians. */
  off: number;
  /** How far out it is drawn and how large, in radii of the planet. */
  distance: number;
  radius: number;
}

/**
 * The moons at a time. A new moon stands with the star and a full one
 * opposite it; between them the moon stands east of the star while it waxes,
 * which is why a waxing moon is up in the evening. declination is how far
 * north of the equator the star stands, in radians: a new moon stands there
 * with it and a full one as far to the other side.
 */
export function moonsNow(calendar: Sky | undefined, time: number, declination = 0): MoonNow[] {
  const sunLon = sunLongitude(frac(time));
  return (calendar?.moons ?? []).slice(0, MOON_NAMES.length).map((m, k) => {
    const phase = moonPhase(m.days, k, time);
    const off = moonOff(calendar, k, time);
    return {
      k,
      name: MOON_NAMES[k],
      days: m.days,
      phase,
      lit: litShare(phase),
      lon: wrapLon(sunLon + phase * TAU),
      lat: off + declination * Math.cos(TAU * phase),
      off,
      distance: DRAWN_AT[k],
      radius: DRAWN_SIZE * Math.cbrt(Math.max(0.02, m.size)),
    };
  });
}

/** How high a moon stands over a place, in radians; below zero it is under the horizon. */
export function moonAltitude(moon: Pick<MoonNow, 'lon' | 'lat'>, lon: number, lat: number): number {
  return Math.asin(Math.max(-1, Math.min(1, Math.sin(lat) * Math.sin(moon.lat) + Math.cos(lat) * Math.cos(moon.lat) * Math.cos(lon - moon.lon))));
}

/** "First moon: waxing gibbous, 78% lit". */
export const moonText = (m: MoonNow): string => `${m.name}: ${phaseName(m.phase)}, ${Math.round(m.lit * 100)}% lit`;

/** The sky over a place in a line: which moons are up and in what phase; '' with no moon. Radians. */
export function skyText(moons: MoonNow[], lon: number, lat: number): string {
  if (moons.length === 0) return '';
  const up = moons.filter((m) => moonAltitude(m, lon, lat) > 0);
  if (up.length === 0) return moons.length === 1 ? 'The moon is down' : 'No moon is up';
  return up.map((m) => `${moons.length === 1 ? 'Moon' : m.name} up, ${phaseName(m.phase)}`).join(' · ');
}

/**
 * A moon's face as an SVG: a dark disc with its lit part, as seen from the
 * north, where a waxing moon is lit on the right.
 */
export function phaseIconSVG(phase: number, size = 14, title = ''): string {
  const r = size / 2 - 0.5;
  const c = size / 2;
  const p = frac(phase);
  const k = Math.cos(TAU * p); // 1 new, -1 full
  const n = (v: number) => String(Math.round(v * 100) / 100);
  const waxing = p < 0.5;
  // The lit edge of the disc from top to bottom, then the terminator back up.
  const outer = `M${n(c)} ${n(c - r)}A${n(r)} ${n(r)} 0 0 ${waxing ? 1 : 0} ${n(c)} ${n(c + r)}`;
  const inner = `A${n(Math.abs(k) * r)} ${n(r)} 0 0 ${k > 0 === waxing ? 0 : 1} ${n(c)} ${n(c - r)}Z`;
  const lit = litShare(p) < 0.004 ? '' : `<path class="moon-lit" d="${outer}${inner}"/>`;
  return (
    `<svg class="moon-icon" xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}" viewBox="0 0 ${size} ${size}"${title ? ' role="img"' : ' aria-hidden="true"'}>` +
    (title ? `<title>${title.replace(/&/g, '&amp;').replace(/</g, '&lt;')}</title>` : '') +
    `<circle class="moon-dark" cx="${n(c)}" cy="${n(c)}" r="${n(r)}"/>${lit}</svg>`
  );
}

// ---- tides ------------------------------------------------------------------

/** A harbour as the tide needs it: where it lies in degrees, how far the water moves at springs, and its number. */
export interface TidePort {
  site: number;
  lon: number;
  rangeM: number;
}

/** What raises the tide: each body's share of the pull, and how long its tide takes to come round, in days. */
function pulls(calendar: Pick<Calendar, 'moons'> | undefined): { share: number; moon: number }[] {
  const moons = (calendar?.moons ?? []).slice(0, MOON_NAMES.length);
  const total = STAR_TIDE + moons.reduce((sum, m) => sum + Math.max(0, m.tide), 0);
  return [{ share: STAR_TIDE / total, moon: -1 }, ...moons.map((m, k) => ({ share: Math.max(0, m.tide) / total, moon: k }))];
}

/**
 * How long high water lags behind the moon's passing at a harbour, as an
 * angle of the tide's own round: every harbour has its own, set by the
 * shape of its bay, and keeps it.
 */
export const portLag = (site: number): number => frac((site + 1) * 0.6180339887) * TAU;

/**
 * How high the water stands at a harbour at a time, in metres above the
 * lowest low water of the springs. Each body raises two tides a day under
 * and opposite itself; where the moons and the star pull together the tide
 * is a spring tide and runs through the harbour's whole range, and where
 * they pull across each other it is a neap and moves less.
 */
export function tideHeight(calendar: Pick<Calendar, 'moons'> | undefined, port: TidePort, time: number): number {
  const half = port.rangeM / 2;
  const sunLon = sunLongitude(frac(time));
  const lon = port.lon * RAD;
  const lag = portLag(port.site);
  const moons = calendar?.moons ?? [];
  let h = half;
  for (const p of pulls(calendar)) {
    const body = p.moon < 0 ? sunLon : sunLon + moonPhase(moons[p.moon].days, p.moon, time) * TAU;
    h += half * p.share * Math.cos(2 * (lon - body) - lag);
  }
  return h;
}

/** One high or low water: the hour at the harbour, as a share of its day, and the water's height. */
export interface TideTurn {
  kind: 'high' | 'low';
  local: number;
  m: number;
}

/** The time at longitude 0 when a harbour's own clock reads `local` on a day. */
const timeAtPort = (port: TidePort, day: number, local: number): number => Math.round(day) + local - port.lon / 360;

/** The high and low waters of one day at a harbour, by its own clock, in order. */
export function tideTable(calendar: Pick<Calendar, 'moons'> | undefined, port: TidePort, day: number, steps = 288): TideTurn[] {
  const at = (i: number) => tideHeight(calendar, port, timeAtPort(port, day, i / steps));
  const out: TideTurn[] = [];
  let before = at(-1);
  let here = at(0);
  for (let i = 0; i < steps; i++) {
    const after = at(i + 1);
    const high = here > before && here >= after;
    const low = here < before && here <= after;
    if (high || low) {
      // The turn of a parabola through the three heights.
      const bend = before - 2 * here + after;
      const shift = bend === 0 ? 0 : (0.5 * (before - after)) / bend;
      out.push({ kind: high ? 'high' : 'low', local: wrapDay((i + shift) / steps), m: Math.max(0, here - 0.25 * (before - after) * shift) });
    }
    before = here;
    here = after;
  }
  return out;
}

/** The water at a harbour right now: its height and whether it is rising. */
export function tideNow(calendar: Pick<Calendar, 'moons'> | undefined, port: TidePort, time: number): { m: number; rising: boolean } {
  const m = tideHeight(calendar, port, time);
  return { m: Math.max(0, m), rising: tideHeight(calendar, port, time + 1 / 1440) > m };
}

const metres = (m: number): string => metresText(m);

/** "High water 03:10 and 15:35 · low water 09:20 and 21:45", by the harbour's own clock. */
export function tideTableText(turns: TideTurn[], dayHours: number): string {
  const part = (kind: TideTurn['kind'], word: string): string => {
    const hours = turns.filter((t) => t.kind === kind).map((t) => clockText(t.local, dayHours));
    return hours.length ? `${word} ${hours.join(' and ')}` : '';
  };
  const text = [part('high', 'high water'), part('low', 'low water')].filter(Boolean).join(' · ');
  return text ? text[0].toUpperCase() + text.slice(1) : 'The water hardly moves';
}

/** "1.8 m and rising": the water now, above the lowest low water. */
export const tideNowText = (now: { m: number; rising: boolean }): string => `${metres(now.m)} and ${now.rising ? 'rising' : 'falling'}`;

/** What a day's tides come to beside the harbour's springs: "a spring tide", "a neap tide", or '' between them. */
export function tideKind(turns: TideTurn[], rangeM: number): string {
  const highs = turns.filter((t) => t.kind === 'high').map((t) => t.m);
  const lows = turns.filter((t) => t.kind === 'low').map((t) => t.m);
  if (!highs.length || !lows.length || !(rangeM > 0)) return '';
  const share = (Math.max(...highs) - Math.min(...lows)) / rangeM;
  if (share >= 0.85) return 'a spring tide';
  if (share <= 0.55) return 'a neap tide';
  return '';
}

/** The range of a day's tide in metres: from its lowest low water to its highest high. */
export function tideRange(turns: TideTurn[]): number {
  const highs = turns.filter((t) => t.kind === 'high').map((t) => t.m);
  const lows = turns.filter((t) => t.kind === 'low').map((t) => t.m);
  return highs.length && lows.length ? Math.max(...highs) - Math.min(...lows) : 0;
}

/** The day's water at a harbour as a small curve, with a mark at the hour it is now (a share of the harbour's day), if one is given. */
export function tideCurveSVG(calendar: Pick<Calendar, 'moons'> | undefined, port: TidePort, day: number, width = 220, height = 44, nowLocal: number | null = null): string {
  const n = 72;
  const top = Math.max(port.rangeM, 0.1);
  const y = (m: number) => Math.round((height - 3 - (Math.max(0, Math.min(top, m)) / top) * (height - 6)) * 10) / 10;
  const x = (i: number) => Math.round((i / n) * width * 10) / 10;
  let d = '';
  for (let i = 0; i <= n; i++) d += `${i ? 'L' : 'M'}${x(i)} ${y(tideHeight(calendar, port, timeAtPort(port, day, i / n)))}`;
  const mark =
    nowLocal === null
      ? ''
      : `<line class="tide-now" x1="${x(wrapDay(nowLocal) * n)}" x2="${x(wrapDay(nowLocal) * n)}" y1="1" y2="${height - 1}"/>`;
  return (
    `<svg class="tide-curve" xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" role="img">` +
    `<title>The water through the day, from midnight to midnight</title>` +
    `<path class="tide-water" d="${d}L${width} ${height}L0 ${height}Z"/><path class="tide-line" d="${d}"/>${mark}</svg>`
  );
}

/**
 * The next high water at a harbour after a time, both in days at longitude
 * 0, with the water's height; null where the water never turns within three
 * days. A tide already falling at `from` is missed: the ship waits for the
 * next one.
 */
export function nextHighWater(calendar: Pick<Calendar, 'moons'> | undefined, port: TidePort, from: number, steps = 288): { time: number; m: number } | null {
  const at = (i: number) => tideHeight(calendar, port, from + i / steps);
  let before = at(0);
  let here = at(1);
  for (let i = 1; i <= 3 * steps; i++) {
    const after = at(i + 1);
    if (here > before && here >= after) {
      const bend = before - 2 * here + after;
      const shift = bend === 0 ? 0 : (0.5 * (before - after)) / bend;
      return { time: from + (i + shift) / steps, m: Math.max(0, here - 0.25 * (before - after) * shift) };
    }
    before = here;
    here = after;
  }
  return null;
}
