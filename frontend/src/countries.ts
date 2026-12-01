// What the views need to know about countries, kept free of rendering so it
// can be tested: ids, colours, the readout and legend texts, when borders
// show, and the shape of a capital's marker.

import type { CityRow, CountryRow } from './api/client';
import { formatWhole } from './ui/probe';

/** Ids in the "country" layer that are not countries. Everything between is one. */
export const COUNTRY_WATER = 0;
export const COUNTRY_UNCLAIMED = 255;

type RGB = [number, number, number];

/** Soft atlas tints. The server hands neighbours different indices, so these never meet. */
const TINTS: RGB[] = [
  [217, 140, 140],
  [143, 180, 220],
  [227, 199, 121],
  [150, 199, 154],
  [195, 160, 216],
  [232, 168, 120],
  [132, 201, 196],
  [214, 217, 138],
  [201, 165, 138],
  [167, 169, 222],
];

function hslToRGB(h: number, s: number, l: number): RGB {
  const a = s * Math.min(l, 1 - l);
  const channel = (n: number) => {
    const k = (n + h * 12) % 12;
    return Math.round(255 * (l - a * Math.max(-1, Math.min(k - 3, 9 - k, 1))));
  };
  return [channel(0), channel(8), channel(4)];
}

/** Colour for a server colour index: ten fixed atlas tints, then generated ones. */
export function countryColor(index: number): RGB {
  if (index >= 0 && index < TINTS.length) return TINTS[index];
  return hslToRGB((Math.abs(index) * 0.61803398875) % 1, 0.5, 0.66);
}

/** The readout line for a country id, or null where there is nothing to say (water). */
export function countryReadout(id: number, rows: CountryRow[]): string | null {
  if (id === COUNTRY_UNCLAIMED) return 'unclaimed';
  const row = rows.find((r) => r.id === id);
  if (!row) return null;
  return `${row.name || row.id} · ${formatWhole(row.areaKm2)} km² · habitability ${row.habitability.toFixed(2)}`;
}

/** The legend's lines. */
export function countriesLegend(stats: { countries?: number; claimedPct?: number }): string[] {
  const n = stats.countries ?? 0;
  return [`${n} ${n === 1 ? 'country' : 'countries'}`, `${(stats.claimedPct ?? 0).toFixed(1)}% of land claimed`];
}

/**
 * Whether border lines and capitals are drawn right now: always on the
 * Countries layer, on other layers when switched on, and never before the
 * countries exist or on a drift frame.
 */
export function bordersVisible(on: boolean, layer: string, hasCountries: boolean, scrubbing: boolean): boolean {
  return hasCountries && !scrubbing && (on || layer === 'countries');
}

/** A closed ring around a capital, as [lon, lat] in radians. */
export function capitalRing(lonDeg: number, latDeg: number, radiusDeg = 0.5, points = 12): [number, number][] {
  const rad = Math.PI / 180;
  const half = Math.PI / 2;
  const lat0 = Math.max(-half, Math.min(half, latDeg * rad));
  const lon0 = lonDeg * rad;
  const r = radiusDeg * rad;
  // Meridians close in towards the poles; widen the ring to keep it round.
  const widen = 1 / Math.max(Math.cos(lat0), 0.05);
  const ring: [number, number][] = [];
  for (let k = 0; k <= points; k++) {
    const a = ((k % points) / points) * 2 * Math.PI;
    ring.push([lon0 + r * Math.cos(a) * widen, Math.max(-half, Math.min(half, lat0 + r * Math.sin(a)))]);
  }
  return ring;
}

export type LabelKind = 'country' | 'capital' | 'city';

/** A name to draw on the map. Positions are in degrees. */
export interface MapLabel {
  text: string;
  lon: number;
  lat: number;
  kind: LabelKind;
}

/** Every name on the map, most important first: countries, then capitals, then cities. */
export function mapLabels(rows: CountryRow[], cities: CityRow[]): MapLabel[] {
  return [
    ...rows.map((r): MapLabel => ({ text: r.name, lon: r.labelLon, lat: r.labelLat, kind: 'country' })),
    ...rows.map((r): MapLabel => ({ text: r.capital, lon: r.lon, lat: r.lat, kind: 'capital' })),
    ...cities.map((c): MapLabel => ({ text: c.name, lon: c.lon, lat: c.lat, kind: 'city' })),
  ];
}

/** The scale, in screen pixels per degree, from which each kind of name is drawn. */
const LABEL_SCALE: Record<LabelKind, number> = { country: 0, capital: 5, city: 9 };

/** Whether a kind of name is drawn at a scale: countries always, capitals closer in, cities closer still. */
export function labelShows(kind: LabelKind, pixelsPerDegree: number): boolean {
  return pixelsPerDegree >= LABEL_SCALE[kind];
}

/** Which labels to draw, given their boxes in order of importance: one that would cover an earlier label is dropped. */
export function declutter(boxes: { x: number; y: number; w: number; h: number }[]): boolean[] {
  const kept: { x: number; y: number; w: number; h: number }[] = [];
  return boxes.map((b) => {
    const clash = kept.some((k) => b.x < k.x + k.w && k.x < b.x + b.w && b.y < k.y + k.h && k.y < b.y + b.h);
    if (!clash) kept.push(b);
    return !clash;
  });
}

/** The capital or city within a short way of a point (degrees), for the readout; null when there is none. */
export function placeNear(lonDeg: number, latDeg: number, rows: CountryRow[], cities: CityRow[], withinDeg = 0.8): string | null {
  const rad = Math.PI / 180;
  const cosLat = Math.cos(latDeg * rad);
  let best: string | null = null;
  let nearest = withinDeg;
  const consider = (lon: number, lat: number, text: string) => {
    const dLon = ((((lon - lonDeg + 180) % 360) + 360) % 360) - 180;
    const d = Math.hypot(dLon * cosLat, lat - latDeg);
    if (d <= nearest) {
      nearest = d;
      best = text;
    }
  };
  for (const r of rows) consider(r.lon, r.lat, `${r.capital} · capital of ${r.name}`);
  for (const c of cities) consider(c.lon, c.lat, c.name);
  return best;
}
