// Measuring between two towns: which town a click means, how far it is as
// the crow flies, and the line to draw for it. The way by road and by sea
// comes from the server; what the panel says about it is worked out here.
// Free of rendering, so it can be tested.

import type { CityRow, CountryRow, Route, RouteLeg } from './api/client';
import { distanceIn, distanceText } from './units';

const RAD = Math.PI / 180;
/** The radius in km of a planet the size of Earth: the default, and what an older server's worlds have. EarthRadiusKm on the server. */
export const RADIUS_KM = 6371;

/**
 * The radius of the world on screen, in km: what a loaded stage says, else
 * the "Planet radius" setting, else Earth's.
 */
export function worldRadiusKm(manifests: Iterable<{ radiusKm?: number }>, setting?: unknown): number {
  const real = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v) && v > 0;
  for (const m of manifests) if (real(m.radiusKm)) return m.radiusKm;
  return real(setting) ? setting : RADIUS_KM;
}

/** Km in one degree of arc: 111.2 on a planet the size of Earth. */
export const kmPerDegree = (radiusKm = RADIUS_KM): number => 111.2 * (radiusKm / RADIUS_KM);

export interface Town {
  /** Its number on the server: the capitals in table order, then the cities. */
  site: number;
  name: string;
  /** Degrees. */
  lon: number;
  lat: number;
  capital: boolean;
  /** The country it lies in, or '' for none. */
  country: string;
}

/** Every town, numbered as the server numbers them. */
export function listTowns(countries: CountryRow[], cities: CityRow[]): Town[] {
  const byId = new Map(countries.map((c) => [c.id, c.name]));
  return [
    ...countries.map((c, k): Town => ({ site: k, name: c.capital, lon: c.lon, lat: c.lat, capital: true, country: c.name })),
    ...cities.map((c, k): Town => ({ site: countries.length + k, name: c.name, lon: c.lon, lat: c.lat, capital: false, country: byId.get(c.country) ?? '' })),
  ];
}

/** The angle between two points, in radians. Positions in degrees. */
export function arc(lonA: number, latA: number, lonB: number, latB: number): number {
  const dLat = (latB - latA) * RAD;
  const dLon = (lonB - lonA) * RAD;
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(latA * RAD) * Math.cos(latB * RAD) * Math.sin(dLon / 2) ** 2;
  return 2 * Math.asin(Math.min(1, Math.sqrt(h)));
}

/** Distance as the crow flies, in km, on a planet of that radius. */
export const crowKm = (a: { lon: number; lat: number }, b: { lon: number; lat: number }, radiusKm = RADIUS_KM): number => radiusKm * arc(a.lon, a.lat, b.lon, b.lat);

/** The town nearest a point and no further than withinDeg of arc from it; null when there is none. */
export function nearestTown(towns: Town[], lon: number, lat: number, withinDeg: number): Town | null {
  let best: Town | null = null;
  let nearest = withinDeg * RAD;
  for (const town of towns) {
    const d = arc(lon, lat, town.lon, town.lat);
    if (d <= nearest) {
      nearest = d;
      best = town;
    }
  }
  return best;
}

/** The shortest line over the planet between two points, as [lon, lat] in degrees, a point every stepDeg or so. */
export function greatCircle(a: { lon: number; lat: number }, b: { lon: number; lat: number }, stepDeg = 1.5): [number, number][] {
  const unit = (p: { lon: number; lat: number }) => {
    const c = Math.cos(p.lat * RAD);
    return [c * Math.cos(p.lon * RAD), c * Math.sin(p.lon * RAD), Math.sin(p.lat * RAD)];
  };
  const u = unit(a);
  const v = unit(b);
  const angle = arc(a.lon, a.lat, b.lon, b.lat);
  const steps = Math.max(1, Math.ceil(angle / (stepDeg * RAD)));
  const line: [number, number][] = [];
  for (let k = 0; k <= steps; k++) {
    const t = k / steps;
    // Between nearly opposite points sin(angle) vanishes; a straight blend still gives a line.
    const s = Math.sin(angle);
    const wa = s > 1e-9 ? Math.sin((1 - t) * angle) / s : 1 - t;
    const wb = s > 1e-9 ? Math.sin(t * angle) / s : t;
    const x = wa * u[0] + wb * v[0];
    const y = wa * u[1] + wb * v[1];
    const z = wa * u[2] + wb * v[2];
    const len = Math.hypot(x, y, z) || 1;
    line.push([Math.atan2(y, x) / RAD, Math.asin(Math.max(-1, Math.min(1, z / len))) / RAD]);
  }
  // The ends are the towns themselves, to the last digit.
  line[0] = [a.lon, a.lat];
  line[line.length - 1] = [b.lon, b.lat];
  return line;
}

/**
 * A line with a point every stepDeg or so, as [lon, lat] in degrees: a
 * stretch longer than that is filled in along the shortest way over the
 * planet. A sea lane may cross an ocean in one stretch; drawn as it is, it
 * would cut through the globe.
 */
export function densify(points: [number, number][], stepDeg = 1.5): [number, number][] {
  const out: [number, number][] = [];
  points.forEach((q, i) => {
    const p = points[i - 1];
    if (p && arc(p[0], p[1], q[0], q[1]) > stepDeg * RAD) out.push(...greatCircle({ lon: p[0], lat: p[1] }, { lon: q[0], lat: q[1] }, stepDeg).slice(1));
    else out.push(q);
  });
  return out;
}

/** "1,240 km"; below ten km, one decimal. */
export function formatKm(km: number): string {
  return distanceText(km);
}

/** How far a walker gets in a day, and a ship under sail, in km. */
export const WALK_KM_PER_DAY = 30;
export const SAIL_KM_PER_DAY = 150;

/** How long a journey takes on foot at 30 km a day: "about 3 weeks". */
export const onFoot = (km: number): string => journey(km, 0);

/** How long a journey takes that is walked for roadKm and sailed for seaKm: "about 3 weeks". */
export function journey(roadKm: number, seaKm: number): string {
  const days = Math.max(roadKm, 0) / WALK_KM_PER_DAY + Math.max(seaKm, 0) / SAIL_KM_PER_DAY;
  if (days < 1) return 'under a day';
  if (days < 14) return `about ${Math.round(days)} ${Math.round(days) === 1 ? 'day' : 'days'}`;
  if (days < 70) return `about ${Math.round(days / 7)} weeks`;
  if (days < 540) return `about ${Math.round(days / 30)} months`;
  return `about ${(days / 365).toFixed(1).replace(/\.0$/, '')} years`;
}

/** "through Vel and Orsa", "through Vel, Orsa and 3 more towns", or '' for a road that passes none. */
export function passing(names: string[]): string {
  if (names.length === 0) return '';
  if (names.length === 1) return `through ${names[0]}`;
  if (names.length === 2) return `through ${names[0]} and ${names[1]}`;
  if (names.length === 3) return `through ${names[0]}, ${names[1]} and ${names[2]}`;
  return `through ${names[0]}, ${names[1]} and ${names.length - 2} more towns`;
}

/**
 * A way in stretches, each by road or by sea. An older server sends only the
 * whole line: that is one stretch of road. Nothing for a way that was not found.
 */
export function routeLegs(route: Route): RouteLeg[] {
  if (!route.found) return [];
  if (route.legs?.length) return route.legs;
  return route.points?.length ? [{ mode: 'road', km: route.km, points: route.points }] : [];
}

/** How much of a way is road and how much sea, in km. An older server says neither: it is all road then. */
export function splitKm(route: Route): { road: number; sea: number } {
  const of = (mode: RouteLeg['mode']) => (route.legs ?? []).filter((l) => l.mode === mode).reduce((sum, l) => sum + l.km, 0);
  const sea = Math.max(route.seaKm ?? of('sea'), 0);
  const road = Math.max(route.roadKm ?? (route.legs?.length ? of('road') : route.km - sea), 0);
  return { road, sea };
}

/** "1,240 km: 800 km by road, 440 km by sea"; the plain distance for a way that never puts to sea. */
export function wayKm(roadKm: number, seaKm: number): string {
  const whole = formatKm(roadKm + seaKm);
  if (!(seaKm > 0)) return whole;
  if (!(roadKm > 0)) return `${whole}, all by sea`;
  return `${whole}: ${formatKm(roadKm)} by road, ${formatKm(seaKm)} by sea`;
}

/** A line of the measure panel: what it is, the figure, and a note under it. */
export type RulerRow = [name: string, value: string, note: string];

/**
 * What the panel says about the way the server found between two towns.
 * straightKm is the distance as the crow flies; names are the towns passed.
 */
export function routeRows(route: Route, straightKm: number, names: string[] = []): RulerRow[] {
  if (!route.found) return [['By road', 'no way', 'No road or sea route links these two towns.']];
  const { road, sea } = splitKm(route);
  const longer = straightKm > 0 ? route.km / straightKm : 1;
  const shape = longer >= 1.05 ? `${longer.toFixed(longer >= 2 ? 1 : 2)} times the straight line` : 'nearly a straight line';
  const note = [shape, passing(names)].filter(Boolean).join(' · ');
  if (!(sea > 0)) {
    return [
      ['By road', formatKm(route.km), note],
      ['On foot', onFoot(route.km), `at ${distanceText(WALK_KM_PER_DAY)} a day`],
    ];
  }
  if (!(road > 0)) {
    return [
      ['By sea', formatKm(route.km), note],
      ['Under sail', journey(0, sea), `at ${distanceText(SAIL_KM_PER_DAY)} a day`],
    ];
  }
  return [
    ['By road and sea', wayKm(road, sea), note],
    ['Journey', journey(road, sea), `on foot at ${distanceText(WALK_KM_PER_DAY)} a day, under sail at ${Math.round(distanceIn(SAIL_KM_PER_DAY))}`],
  ];
}
