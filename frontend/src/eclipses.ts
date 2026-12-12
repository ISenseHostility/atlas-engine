// Eclipses: when a moon passes between the planet and its star and its
// shadow falls on the planet, and when a moon passes through the shadow the
// planet throws. Both happen only at a new or a full moon that falls near
// one of the two places where the moon's round crosses the plane the planet
// goes round its star in, and those places drift (moons.ts), so eclipses
// come in seasons. Worked out in radii of the planet, on the plane through
// its centre that faces the star. Free of rendering, so it can be tested.

import type { Calendar, Moon } from './api/client';
import { MOON_NAMES, moonOff, moonPhase, phaseStart } from './moons';

const TAU = 2 * Math.PI;
const RAD = Math.PI / 180;

/** How large the star's disc is in the sky, as a radius: a star like the Sun at a year like Earth's. */
const STAR_RADIUS = 0.267 * RAD;
/** A moon like Earth's: how far out it stands and how large it is, in radii of a planet like Earth, and its month in hours. */
const EARTH_MOON_AT = 60.27;
const EARTH_MOON_RADIUS = 0.2727;
const EARTH_MONTH_HOURS = 29.53 * 24;
/**
 * A moon's round is not quite a circle: it comes this share nearer and
 * farther, once in a little less than a month. Near, a moon like Earth's
 * covers the star whole; far, it leaves a ring.
 */
const SWING = 0.055;
const SWING_ROUND = 0.933;

type Sky = Pick<Calendar, 'moons'> & { yearDays?: number };

const wrap = (a: number): number => ((((a + Math.PI) % TAU) + TAU) % TAU) - Math.PI;
const clamp01 = (v: number): number => Math.max(0, Math.min(1, v));

/**
 * How far out a moon stands on the whole and how large it is, in radii of
 * the planet: a moon that takes longer to go round stands farther out, and
 * a heavier one is larger, both as for a planet like Earth.
 */
export function moonBody(m: Pick<Moon, 'hours' | 'size'>): { distance: number; radius: number } {
  const hours = m.hours > 0 ? m.hours : EARTH_MONTH_HOURS;
  return {
    distance: EARTH_MOON_AT * Math.pow(hours / EARTH_MONTH_HOURS, 2 / 3),
    radius: EARTH_MOON_RADIUS * Math.cbrt(Math.max(0.001, m.size)),
  };
}

/** Moon k as it stands at a time: how far out, how large, and the shadows it throws on the planet: the half shadow's radius, and the full shadow's (below zero the moon is too small in the sky to cover the star, and leaves a ring). */
function bodyAt(m: Moon, k: number, time: number): { penumbra: number; umbra: number; distance: number; radius: number } {
  const b = moonBody(m);
  const distance = b.distance * (1 - SWING * Math.cos(TAU * (time / (m.days * SWING_ROUND) + k / 3)));
  const spread = distance * Math.tan(STAR_RADIUS);
  return { penumbra: b.radius + spread, umbra: b.radius - spread, distance, radius: b.radius };
}

/** A moon's shadow on the plane through the planet's centre that faces the star. */
export interface Shadow {
  k: number;
  /** Where its axis crosses the plane, in radii: east and north of the centre. */
  x: number;
  y: number;
  /** The radius of the half shadow and of the full one; the full one is below zero where the moon leaves a ring of the star. */
  penumbra: number;
  umbra: number;
}

/** Where moon k stands against the line through the planet and the star, in radii: east and north of it, on the star's side (toward > 0) or the far one. */
function offset(sky: Sky, k: number, time: number, far: boolean): { x: number; y: number; toward: number } {
  const m = sky.moons[k];
  const { distance } = bodyAt(m, k, time);
  const turn = wrap(moonPhase(m.days, k, time) * TAU - (far ? Math.PI : 0));
  const off = moonOff(sky, k, time);
  return { x: distance * Math.sin(turn) * Math.cos(off), y: distance * Math.sin(off), toward: Math.cos(turn) };
}

/** The moon's shadow that lies on the planet at a time, the deepest of them if two do; null when none does. */
export function shadowNow(calendar: Sky | undefined, time: number): Shadow | null {
  let best: Shadow | null = null;
  let least = Infinity;
  (calendar?.moons ?? []).slice(0, MOON_NAMES.length).forEach((m, k) => {
    const o = offset(calendar!, k, time, false);
    const s = bodyAt(m, k, time);
    const q = Math.hypot(o.x, o.y);
    if (o.toward <= 0 || q >= 1 + s.penumbra || q - s.penumbra >= least) return;
    least = q - s.penumbra;
    best = { k, x: o.x, y: o.y, penumbra: s.penumbra, umbra: s.umbra };
  });
  return best;
}

/** How deep moon k stands in the planet's full shadow: 0 clear of it, 1 wholly inside. */
export function moonShade(calendar: Sky | undefined, k: number, time: number): number {
  const m = calendar?.moons[k];
  if (!m) return 0;
  const o = offset(calendar!, k, time, true);
  if (o.toward <= 0) return 0;
  const s = bodyAt(m, k, time);
  // The planet's full shadow narrows with distance as the star's light closes in behind it.
  const dark = 1 - s.distance * Math.tan(STAR_RADIUS);
  return clamp01((dark + s.radius - Math.hypot(o.x, o.y)) / (2 * s.radius));
}

export type EclipseKind = 'total' | 'annular' | 'partial';

/** What a place sees of an eclipse of the star. */
export interface StarCover {
  k: number;
  kind: EclipseKind;
  /** How much of the star's width the moon covers, 0 to 1. */
  covered: number;
}

/**
 * What a place sees of the star while a moon's shadow lies on the planet;
 * null where the star is down or the shadow does not reach. sunLon and
 * declination say where the star stands; all in radians.
 */
export function starCover(shadow: Shadow | null, sunLon: number, declination: number, lon: number, lat: number): StarCover | null {
  if (!shadow) return null;
  const h = lon - sunLon;
  const east = Math.cos(lat) * Math.sin(h);
  const north = Math.sin(lat) * Math.cos(declination) - Math.cos(lat) * Math.sin(declination) * Math.cos(h);
  const up = Math.sin(lat) * Math.sin(declination) + Math.cos(lat) * Math.cos(declination) * Math.cos(h);
  if (up <= 0) return null;
  const d = Math.hypot(east - shadow.x, north - shadow.y);
  if (d >= shadow.penumbra) return null;
  if (d <= Math.abs(shadow.umbra)) {
    const total = shadow.umbra >= 0;
    return { k: shadow.k, kind: total ? 'total' : 'annular', covered: total ? 1 : (shadow.penumbra + shadow.umbra) / (shadow.penumbra - shadow.umbra) };
  }
  return { k: shadow.k, kind: 'partial', covered: clamp01((shadow.penumbra - d) / (shadow.penumbra - shadow.umbra)) };
}

/** The place under the middle of a moon's shadow, in radians; the nearest place on the planet's edge where the middle passes it by. */
export function shadowPlace(shadow: Shadow, sunLon: number, declination: number): [number, number] {
  const q = Math.hypot(shadow.x, shadow.y);
  const k = q > 0.999 ? 0.999 / q : 1;
  const x = shadow.x * k;
  const y = shadow.y * k;
  const z = Math.sqrt(Math.max(0, 1 - x * x - y * y));
  const lat = Math.asin(Math.max(-1, Math.min(1, y * Math.cos(declination) + z * Math.sin(declination))));
  return [wrap(sunLon + Math.atan2(x, z * Math.cos(declination) - y * Math.sin(declination))), lat];
}

/** One eclipse. */
export interface Eclipse {
  /** 'star': a moon covers the star, seen where its shadow falls. 'moon': the moon goes dark, seen wherever it is up. */
  of: 'star' | 'moon';
  k: number;
  kind: EclipseKind;
  /** Its middle, in days on the clock, and half its length from the first touch of shadow to the last, in days. */
  time: number;
  half: number;
}

/** The eclipse a new (far = false) or full moon brings, if it brings one. */
function atSyzygy(sky: Sky, k: number, time: number, far: boolean): Eclipse | null {
  const m = sky.moons[k];
  const s = bodyAt(m, k, time);
  const miss = Math.abs(offset(sky, k, time, far).y);
  // How fast the moon moves across the line to the star, in radii a day.
  const speed = (s.distance * TAU) / m.days;
  if (!far) {
    const reach = 1 + s.penumbra;
    if (miss >= reach) return null;
    const kind: EclipseKind = miss < 1 + Math.abs(s.umbra) ? (s.umbra >= 0 ? 'total' : 'annular') : 'partial';
    return { of: 'star', k, kind, time, half: Math.sqrt(reach * reach - miss * miss) / speed };
  }
  const dark = 1 - s.distance * Math.tan(STAR_RADIUS);
  const reach = dark + s.radius;
  if (dark <= 0 || miss >= reach) return null;
  return { of: 'moon', k, kind: miss < dark - s.radius ? 'total' : 'partial', time, half: Math.sqrt(reach * reach - miss * miss) / speed };
}

/** The eclipses whose middle falls from one time up to another, in days on the clock, earliest first. */
export function eclipsesBetween(calendar: Sky | undefined, from: number, to: number): Eclipse[] {
  const out: Eclipse[] = [];
  (calendar?.moons ?? []).slice(0, MOON_NAMES.length).forEach((m, k) => {
    if (!(m.days > 0)) return;
    for (const far of [false, true]) {
      // New moons fall where the phase comes round to 0, full ones half a round on.
      const first = Math.ceil(from / m.days + phaseStart(k) - (far ? 0.5 : 0));
      for (let n = first; ; n++) {
        const time = (n + (far ? 0.5 : 0) - phaseStart(k)) * m.days;
        if (time >= to) break;
        const e = atSyzygy(calendar!, k, time, far);
        if (e) out.push(e);
      }
    }
  });
  return out.sort((a, b) => a.time - b.time || a.k - b.k);
}

/** The first eclipse whose middle is still to come, looked for some years ahead; null when none comes. */
export function nextEclipse(calendar: Sky | undefined, from: number, years = 12): Eclipse | null {
  const year = calendar?.yearDays && calendar.yearDays > 0 ? calendar.yearDays : 360;
  for (let y = 0; y < years; y++) {
    const found = eclipsesBetween(calendar, from + y * year, from + (y + 1) * year);
    if (found.length > 0) return found[0];
  }
  return null;
}

/** The eclipse under way at a time: one whose shadow has touched and not yet left; null for none. */
export function eclipseNow(calendar: Sky | undefined, time: number): Eclipse | null {
  const longest = Math.max(0, ...(calendar?.moons ?? []).map((m) => m.days)) / 4 + 1;
  return eclipsesBetween(calendar, time - longest, time + longest).find((e) => Math.abs(e.time - time) <= e.half) ?? null;
}

/** How many eclipses of the star and of the moons a year brings, taken over many years. */
export function eclipsesAYear(calendar: Sky | undefined, years = 40): { star: number; moon: number } {
  const year = calendar?.yearDays && calendar.yearDays > 0 ? calendar.yearDays : 360;
  const all = eclipsesBetween(calendar, 0, years * year);
  const star = all.filter((e) => e.of === 'star').length;
  return { star: star / years, moon: (all.length - star) / years };
}

const moonName = (moons: number, k: number): string => (moons === 1 ? 'moon' : MOON_NAMES[k].toLowerCase());
const cap = (s: string): string => s.charAt(0).toUpperCase() + s.slice(1);

/** "Total eclipse of the star by the first moon", "Partial eclipse of the moon". */
export function eclipseText(e: Eclipse, moons: number): string {
  const name = moonName(moons, e.k);
  return e.of === 'star' ? `${cap(e.kind)} eclipse of the star by the ${name}` : `${cap(e.kind)} eclipse of the ${name}`;
}

/** What a place sees of the star's eclipse, in a line. */
export function starCoverText(c: StarCover, moons: number): string {
  const name = moonName(moons, c.k);
  if (c.kind === 'total') return `Total: the ${name} covers the star`;
  if (c.kind === 'annular') return `A ring of the star round the ${name}`;
  return `The ${name} covers ${Math.max(1, Math.round(c.covered * 100))}% of the star’s width`;
}

/** A moon in the planet's shadow, in a line; '' when it is clear of it. */
export function moonShadeText(shade: number, moons: number, k: number): string {
  if (shade <= 0) return '';
  const name = cap(moonName(moons, k));
  return shade >= 1 ? `${name} wholly in the planet’s shadow` : `${name} ${Math.max(1, Math.round(shade * 100))}% in the planet’s shadow`;
}
