// What the views need to know about countries and the names on the map, kept
// free of rendering so it can be tested: ids, colours, the readout and legend
// texts, when borders show, which names show, and the shape of a capital's
// marker.

import type { CityRow, CountryRow, FeatureRow, PlaceKind } from './api/client';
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

/** A head count in words: "4.2 million", "1.05 billion", or the plain number below a million. */
export function formatPeople(count: number): string {
  const short = (v: number) => (v >= 100 ? v.toFixed(0) : v.toFixed(v >= 10 ? 1 : 2).replace(/\.?0+$/, ''));
  if (count >= 1e9) return `${short(count / 1e9)} billion`;
  if (count >= 1e6) return `${short(count / 1e6)} million`;
  return formatWhole(count);
}

/** " · 4.2 million people", or nothing when there is no count. */
const people = (count: number | undefined) => (count && count > 0 ? ` · ${formatPeople(count)} people` : '');

/** The readout line for a country id, or null where there is nothing to say (water). */
export function countryReadout(id: number, rows: CountryRow[]): string | null {
  if (id === COUNTRY_UNCLAIMED) return 'unclaimed';
  const row = rows.find((r) => r.id === id);
  if (!row) return null;
  return `${row.name || row.id} · ${formatWhole(row.areaKm2)} km²${people(row.population)} · habitability ${row.habitability.toFixed(2)}`;
}

/** The legend's lines. */
export function countriesLegend(stats: { countries?: number; claimedPct?: number; population?: number; roadKm?: number; places?: number }): string[] {
  const n = stats.countries ?? 0;
  const lines = [`${n} ${n === 1 ? 'country' : 'countries'}`, `${(stats.claimedPct ?? 0).toFixed(1)}% of land claimed`];
  if (stats.population) lines.push(`${formatPeople(stats.population)} people`);
  if (stats.roadKm) lines.push(`${formatWhole(stats.roadKm)} km of road`);
  if (stats.places) lines.push(`${stats.places} named places`);
  return lines;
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

export type LabelKind = 'country' | 'capital' | 'city' | PlaceKind;

/** A name to draw on the map. Positions are in degrees. */
export interface MapLabel {
  text: string;
  lon: number;
  lat: number;
  kind: LabelKind;
  /** For geography: how large the thing named is, in degrees of arc. */
  extent?: number;
}

const KM_PER_DEGREE = 111.2;

/** How large a named piece of geography is, in degrees of arc: the side of a square of its area, or a river's length. */
export function featureExtent(feature: FeatureRow): number {
  return (feature.kind === 'river' ? feature.size : Math.sqrt(Math.max(feature.size, 0))) / KM_PER_DEGREE;
}

/**
 * Every name on the map, most important first: countries, then the geography
 * from the largest down, then capitals, then cities.
 */
export function mapLabels(rows: CountryRow[], cities: CityRow[], features: FeatureRow[] = []): MapLabel[] {
  const places = features
    .map((f): MapLabel => ({ text: f.name, lon: f.lon, lat: f.lat, kind: f.kind, extent: featureExtent(f) }))
    .sort((a, b) => b.extent! - a.extent!);
  return [
    ...rows.map((r): MapLabel => ({ text: r.name, lon: r.labelLon, lat: r.labelLat, kind: 'country' })),
    ...places,
    ...rows.map((r): MapLabel => ({ text: r.capital, lon: r.lon, lat: r.lat, kind: 'capital' })),
    ...cities.map((c): MapLabel => ({ text: c.name, lon: c.lon, lat: c.lat, kind: 'city' })),
  ];
}

/** The scale, in screen pixels per degree, from which the name of a country or town is drawn. */
const LABEL_SCALE = { country: 0, capital: 5, city: 9 };

/**
 * How large, in screen pixels, a piece of geography must be drawn before its
 * name shows; and for the largest kinds, the size past which the name would
 * only be in the way.
 */
const PLACE_PIXELS: Record<PlaceKind, [number, number]> = {
  continent: [150, 2400],
  ocean: [90, 3600],
  sea: [60, Infinity],
  range: [70, Infinity],
  desert: [70, Infinity],
  river: [110, Infinity],
  lake: [30, Infinity],
  island: [26, Infinity],
};

/**
 * Whether a name is drawn at a scale. Countries always, capitals closer in,
 * cities closer still; geography once the thing itself is large enough on
 * screen (extent is its size in degrees).
 */
export function labelShows(kind: LabelKind, pixelsPerDegree: number, extent = 0): boolean {
  if (kind === 'country' || kind === 'capital' || kind === 'city') return pixelsPerDegree >= LABEL_SCALE[kind];
  const [from, to] = PLACE_PIXELS[kind];
  const pixels = extent * pixelsPerDegree;
  return pixels >= from && pixels <= to;
}

/** Whether a name is centred on its point (an area's name) or set beside a marker (a town's). */
export const labelCentred = (kind: LabelKind): boolean => kind !== 'capital' && kind !== 'city';

export interface LabelBox {
  x: number;
  y: number;
  w: number;
  h: number;
  /** Drawn faintly under everything else: it neither covers a name nor gives way to one. */
  under?: boolean;
}

/** Which labels to draw, given their boxes in order of importance: one that would cover an earlier label is dropped. */
export function declutter(boxes: LabelBox[]): boolean[] {
  const kept: LabelBox[] = [];
  return boxes.map((b) => {
    if (b.under) return true;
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
  for (const r of rows) consider(r.lon, r.lat, `${r.capital} · capital of ${r.name}${people(r.capitalPopulation)}`);
  for (const c of cities) consider(c.lon, c.lat, `${c.name}${people(c.population)}`);
  return best;
}
