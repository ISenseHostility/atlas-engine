// The regional zoom: a square of the planet worked out again on a fine
// raster. This file holds what the browser needs to know about one without
// touching the page: where its square lies on the planet, how big it may be,
// what its readout says, and how its view pans and zooms.

import type { BiomeDef, RegionData } from './api/client';
import type { Found } from './search';

const RAD = Math.PI / 180;

/** Widths a region comes in, km. Those over the planet's limit are left out. */
export const REGION_SIZES_KM = [150, 300, 600, 1200, 2400];
/** The rasters a region comes in, pixels a side, with their names. */
export const REGION_DETAILS = [
  { size: 512, name: 'Fine' },
  { size: 768, name: 'Finer' },
  { size: 1024, name: 'Finest' },
];
export const DEFAULT_REGION = { sizeKm: 600, size: 768 };

/** The widest region a planet allows, km: half its radius, at most 3,000 km. The server holds to the same. */
export function maxRegionKm(radiusKm: number): number {
  return Math.max(100, Math.min(3000, Math.floor(0.5 * radiusKm)));
}

/** The sizes on offer for a planet: the fixed steps under its limit. */
export function regionSizes(radiusKm: number): number[] {
  const most = maxRegionKm(radiusKm);
  const sizes = REGION_SIZES_KM.filter((km) => km <= most);
  return sizes.length ? sizes : [most];
}

/** About how far apart the cells of a world's grid lie, km: an icosphere of this level, its cells hexagons. */
export function worldCellKm(level: number, radiusKm: number): number {
  const cells = 10 * 4 ** level + 2;
  return radiusKm * Math.sqrt((8 * Math.PI) / (Math.sqrt(3) * cells));
}

type Vec = [number, number, number];
const unit = (lon: number, lat: number): Vec => [Math.cos(lat) * Math.cos(lon), Math.cos(lat) * Math.sin(lon), Math.sin(lat)];
const norm = (v: Vec): Vec => {
  const l = Math.hypot(v[0], v[1], v[2]);
  return [v[0] / l, v[1] / l, v[2] / l];
};

/**
 * The region's frame as the server sets it up: a gnomonic projection about
 * the centre, x east and y south. Degrees in, a function from raster
 * position (0…size) to lon/lat in degrees out.
 */
export function regionFrame(lonDeg: number, latDeg: number, sizeKm: number, radiusKm: number, size = 1): (x: number, y: number) => [number, number] {
  const c = unit(lonDeg * RAD, latDeg * RAD);
  // East along increasing longitude; at a pole any tangent will do.
  let east: Vec = [-c[1], c[0], 0];
  east = Math.hypot(east[0], east[1]) < 1e-9 ? [0, 1, 0] : norm(east);
  const north: Vec = norm([c[1] * east[2] - c[2] * east[1], c[2] * east[0] - c[0] * east[2], c[0] * east[1] - c[1] * east[0]]);
  const half = Math.tan(sizeKm / 2 / radiusKm);
  return (x, y) => {
    const u = ((x / size) * 2 - 1) * half;
    const v = (1 - (y / size) * 2) * half;
    const p = norm([c[0] + east[0] * u + north[0] * v, c[1] + east[1] * u + north[1] * v, c[2] + east[2] * u + north[2] * v]);
    return [Math.atan2(p[1], p[0]) / RAD, Math.asin(Math.max(-1, Math.min(1, p[2]))) / RAD];
  };
}

/** The outline of a region on the planet: a closed loop of lon/lat in degrees, perSide points to a side. */
export function regionOutline(lonDeg: number, latDeg: number, sizeKm: number, radiusKm: number, perSide = 12): [number, number][] {
  const at = regionFrame(lonDeg, latDeg, sizeKm, radiusKm);
  const out: [number, number][] = [];
  const corners: [number, number][] = [
    [0, 0],
    [1, 0],
    [1, 1],
    [0, 1],
  ];
  for (let k = 0; k < 4; k++) {
    const [ax, ay] = corners[k];
    const [bx, by] = corners[(k + 1) % 4];
    for (let i = 0; i < perSide; i++) {
      const t = i / perSide;
      out.push(at(ax + (bx - ax) * t, ay + (by - ay) * t));
    }
  }
  out.push(out[0]);
  // Longitudes are unwrapped so a loop across the antimeridian stays one loop.
  for (let i = 1; i < out.length; i++) {
    let lon = out[i][0];
    while (lon - out[i - 1][0] > 180) lon -= 360;
    while (lon - out[i - 1][0] < -180) lon += 360;
    out[i] = [lon, out[i][1]];
  }
  return out;
}

/** A whole number with thousands separators. */
export const whole = (v: number): string => Math.round(v).toLocaleString('en-US').replace('-', '−');

/** km with one decimal under ten. */
export const kmText = (v: number): string => (v < 10 ? (Math.round(v * 10) / 10).toString() : whole(v));

/** What a region's detail means: the size of a pixel and how much finer that is than the world's grid. */
export function describeDetail(sizeKm: number, size: number, worldKm: number): string {
  const px = sizeKm / size;
  const finer = worldKm / px;
  const pixel = px < 1 ? `${whole(px * 1000)} m` : `${kmText(px)} km`;
  return `About ${pixel} a pixel: ${finer >= 10 ? whole(finer) : kmText(finer)} times finer than the world's grid.`;
}

/** A latitude and longitude in words: 12.34° N, 56.78° W. */
export function latLonText(lon: number, lat: number): string {
  const f = (v: number) => Math.abs(v).toFixed(2);
  return `${f(lat)}° ${lat >= 0 ? 'N' : 'S'}, ${f(lon)}° ${lon >= 0 ? 'E' : 'W'}`;
}

/** The scale bar: a round length in km and how many screen pixels it spans, about target long. */
export function scaleBar(kmPerScreenPixel: number, target = 110): { km: number; px: number; text: string } {
  const want = kmPerScreenPixel * target;
  const pow = 10 ** Math.floor(Math.log10(want));
  const step = [1, 2, 5, 10].map((k) => k * pow).filter((k) => k <= want).pop() ?? pow;
  const text = step < 1 ? `${whole(step * 1000)} m` : `${whole(step)} km`;
  return { km: step, px: step / kmPerScreenPixel, text };
}

/** How wide a river is drawn, in screen pixels, from its discharge in m³/s. */
export function riverWidth(q: number, zoom = 1): number {
  const base = 0.55 + 0.55 * Math.log10(1 + Math.max(0, q));
  return Math.max(0.6, Math.min(7, base * Math.min(2, Math.sqrt(Math.max(zoom, 0.25)))));
}

/** What the server reads at a pixel of a region. */
export interface RegionProbe {
  lon: number;
  lat: number;
  height: number;
  water?: 'sea' | 'lake';
  depth?: number;
  tempMean: number;
  tempWarm: number;
  tempCold: number;
  precip: number;
  biome: string;
  discharge?: number;
  ice?: number;
  country?: string;
  culture?: string;
  density?: number;
}

const deg = (v: number) => `${v.toFixed(1).replace('-', '−')} °C`;

/** The readout of a pixel, a line each: ground, climate, water, people, where. */
export function probeLines(p: RegionProbe): string[] {
  const lines: string[] = [];
  if (p.water === 'sea') lines.push(`Sea · ${whole(p.depth ?? -p.height)} m deep`);
  else if (p.water === 'lake') lines.push(`Lake · ${whole(p.depth ?? 0)} m deep · its bed ${whole(p.height)} m`);
  else lines.push(`${whole(p.height)} m · ${p.biome}`);
  if (p.ice && p.ice > 0) lines.push(`Ice sheet · ${whole(p.ice)} m thick`);
  lines.push(`${deg(p.tempMean)} a year (${deg(p.tempCold)} to ${deg(p.tempWarm)}) · ${whole(p.precip)} mm of rain`);
  if (p.discharge && p.discharge >= 1) lines.push(`A river of ${p.discharge >= 10 ? whole(p.discharge) : p.discharge.toFixed(1)} m³/s`);
  const people = [p.country, p.culture ? `${p.culture} lands` : '', p.density && p.density >= 0.1 ? `${p.density >= 10 ? whole(p.density) : p.density.toFixed(1)} people per km²` : '']
    .filter((s) => s)
    .join(' · ');
  if (people) lines.push(people);
  lines.push(latLonText(p.lon, p.lat));
  return lines;
}

/** The biomes a region holds, most first, with their share; those under 0.5 % are left out. */
export function regionBiomes(table: BiomeDef[], pct: Record<string, number>): (BiomeDef & { pct: number })[] {
  return table
    .map((b) => ({ ...b, pct: pct[String(b.id)] ?? 0 }))
    .filter((b) => b.pct >= 0.5)
    .sort((a, b) => b.pct - a.pct);
}

/**
 * The region view's camera: which raster point is in the middle of the
 * screen and how many screen pixels a raster pixel spans.
 */
export class RegionCamera {
  cx = 0;
  cy = 0;
  scale = 1;
  constructor(
    public size: number,
    public width = 1,
    public height = 1,
  ) {
    this.fit();
  }

  /** The scale that shows the whole raster. */
  fitScale(): number {
    return (Math.min(this.width, this.height) / this.size) * 0.96;
  }

  fit(): void {
    this.cx = this.cy = this.size / 2;
    this.scale = this.fitScale();
  }

  resize(width: number, height: number): void {
    const fitted = Math.abs(this.scale - this.fitScale()) < 1e-9;
    this.width = width;
    this.height = height;
    if (fitted) this.scale = this.fitScale();
    this.clamp();
  }

  /** The raster position under a screen point. */
  toRaster(sx: number, sy: number): [number, number] {
    return [this.cx + (sx - this.width / 2) / this.scale, this.cy + (sy - this.height / 2) / this.scale];
  }

  /** The screen point of a raster position. */
  toScreen(x: number, y: number): [number, number] {
    return [(x - this.cx) * this.scale + this.width / 2, (y - this.cy) * this.scale + this.height / 2];
  }

  /** Slides the view by a drag of dx, dy screen pixels. */
  pan(dx: number, dy: number): void {
    this.cx -= dx / this.scale;
    this.cy -= dy / this.scale;
    this.clamp();
  }

  /** Zooms by factor about a screen point, which stays where it is. */
  zoomAt(factor: number, sx: number, sy: number): void {
    const [x, y] = this.toRaster(sx, sy);
    this.scale = Math.max(this.fitScale() * 0.8, Math.min(24, this.scale * factor));
    this.cx = x - (sx - this.width / 2) / this.scale;
    this.cy = y - (sy - this.height / 2) / this.scale;
    this.clamp();
  }

  /** The middle of the view stays on the raster. */
  private clamp(): void {
    this.cx = Math.max(0, Math.min(this.size, this.cx));
    this.cy = Math.max(0, Math.min(this.size, this.cy));
  }
}

// ---- regions that travel with the recipe ---------------------------------

/** A square of the regional zoom, kept by name. Degrees, km, pixels a side. */
export interface SavedRegion {
  name?: string;
  lon: number;
  lat: number;
  sizeKm: number;
  size: number;
}

export const SAVED_REGION_LIMIT = 24;
const REGION_NAME_LIMIT = 40;

const round3 = (v: number): number => Math.round(v * 1000) / 1000 || 0;

function cleanRegion(r: { name?: unknown; lon: unknown; lat: unknown; sizeKm: unknown; size?: unknown }): SavedRegion | null {
  const { lon, lat, sizeKm } = r;
  if (typeof lon !== 'number' || typeof lat !== 'number' || typeof sizeKm !== 'number') return null;
  if (!Number.isFinite(lon) || !Number.isFinite(lat) || !Number.isFinite(sizeKm) || sizeKm <= 0) return null;
  let x = round3(((((lon + 180) % 360) + 360) % 360) - 180);
  if (x >= 180) x -= 360;
  const size = REGION_DETAILS.some((d) => d.size === r.size) ? (r.size as number) : DEFAULT_REGION.size;
  const name = typeof r.name === 'string' ? Array.from(r.name.replace(/\s+/g, ' ').trim()).slice(0, REGION_NAME_LIMIT).join('').trim() : '';
  return { ...(name ? { name } : {}), lon: x, lat: round3(Math.max(-90, Math.min(90, lat))), sizeKm: Math.round(Math.max(1, Math.min(20000, sizeKm))), size };
}

const sameSquare = (a: SavedRegion, b: SavedRegion): boolean => a.lon === b.lon && a.lat === b.lat && a.sizeKm === b.sizeKm && a.size === b.size;

/** Reads the open region, "lon,lat,sizeKm,size"; null when there is none. */
export function parseOpenRegion(text: unknown): SavedRegion | null {
  if (typeof text !== 'string' || text.trim() === '') return null;
  const parts = text.split(',').map((p) => (p.trim() === '' ? NaN : Number(p)));
  if (parts.length !== 4 || parts.some((v) => !Number.isFinite(v))) return null;
  return cleanRegion({ lon: parts[0], lat: parts[1], sizeKm: parts[2], size: parts[3] });
}

/** Writes the open region as the setting holds it; none is the empty text. */
export function openRegionText(r: SavedRegion | null): string {
  const c = r ? cleanRegion(r) : null;
  return c ? `${c.lon},${c.lat},${c.sizeKm},${c.size}` : '';
}

/** Reads the kept regions; what is not one is left out, as is a second one of the same square. */
export function parseSavedRegions(text: unknown): SavedRegion[] {
  if (typeof text !== 'string' || text.trim() === '') return [];
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return [];
  }
  if (!Array.isArray(raw)) return [];
  const out: SavedRegion[] = [];
  for (const item of raw) {
    if (out.length === SAVED_REGION_LIMIT) break;
    const r = item && typeof item === 'object' ? cleanRegion(item as never) : null;
    if (r && !out.some((o) => sameSquare(o, r))) out.push(r);
  }
  return out;
}

/** Writes the kept regions as the setting holds them; none is the empty text. */
export function serialiseSavedRegions(list: SavedRegion[]): string {
  if (list.length === 0) return '';
  return `[${list.map((r) => `{${r.name ? `"name":${JSON.stringify(r.name)},` : ''}"lon":${r.lon},"lat":${r.lat},"sizeKm":${r.sizeKm},"size":${r.size}}`).join(',')}]`;
}

/** The list with one more, or with the same square under its new name; unchanged when it is full. */
export function keepRegion(list: SavedRegion[], region: SavedRegion, name: string): SavedRegion[] {
  const made = cleanRegion({ ...region, name });
  if (!made) return list;
  const at = list.findIndex((o) => sameSquare(o, made));
  if (at >= 0) return list.map((o, i) => (i === at ? made : o));
  return list.length < SAVED_REGION_LIMIT ? [...list, made] : list;
}

export const dropRegion = (list: SavedRegion[], index: number): SavedRegion[] => list.filter((_, i) => i !== index);

/** Where a kept square is in the list, or -1. */
export const savedIndex = (list: SavedRegion[], region: SavedRegion): number => {
  const made = cleanRegion(region);
  return made ? list.findIndex((o) => sameSquare(o, made)) : -1;
};

/** A kept region in a line: its name, or where it lies, and how wide it is. */
export const savedRegionText = (r: SavedRegion): string => `${r.name || latLonText(r.lon, r.lat)} · ${kmText(r.sizeKm)} km`;

/** What a hex of a region's hex page spans, km: the smallest round size with at most 32 down the page. The server picks the same. */
export function hexKmFor(sizeKm: number): number {
  const nice = [1, 2, 3, 5, 6, 10, 12, 15, 20, 24, 25, 30, 40, 50, 60, 100, 120, 150, 200, 250, 300];
  return nice.find((km) => sizeKm / km <= 32) ?? nice[nice.length - 1];
}

/** A ruin of a region, as far as its rank and its line need it. */
interface RuinLike {
  kind: string;
  yearsAgo: number;
  people?: number;
}

/** What a ruin was, in a word or two. */
const RUIN_KINDS: Record<string, string> = { town: 'Lost town', mine: 'Mining town', seat: 'Fallen court', disaster: 'Left after a disaster' };

/** The ruins with the most to show first: the towns that held the most people, then the courts, then the rest; the older first among equals. */
export function ruinsByRank<T extends RuinLike>(ruins: T[]): T[] {
  const rank = (r: RuinLike) => (r.people ?? 0) + (r.kind === 'seat' ? 0.5 : 0);
  return [...ruins].sort((a, b) => rank(b) - rank(a) || b.yearsAgo - a.yearsAgo);
}

/** One line about a ruin: "Lost town · 4,200 people · left 350 years ago". */
export function ruinLine(r: RuinLike): string {
  const parts = [RUIN_KINDS[r.kind] ?? 'Ruin'];
  if (r.people) parts.push(`${whole(r.people)} people`);
  parts.push(r.yearsAgo > 0 ? `left ${whole(r.yearsAgo)} years ago` : 'left within living memory');
  return parts.join(' · ');
}

const REGION_SIGHTS: Record<string, string> = { peak: 'Summit', volcano: 'Volcano', waterfall: 'Waterfall', canyon: 'Gorge', strait: 'Strait', pass: 'Mountain pass', delta: 'River delta', lake: 'Lake', island: 'Island' };

/**
 * Every name of an open region, for Find: its towns and villages, its sights
 * (the finer ones only this raster finds among them), its ruins and the
 * names written across it. Each carries where it lies on the raster.
 */
export function regionFound(data: Pick<RegionData, 'towns' | 'villages' | 'sights' | 'ruins' | 'labels'>): Found[] {
  const out: Found[] = [];
  const at = (p: { x: number; y: number }): Pick<Found, 'lon' | 'lat' | 'span' | 'region'> => ({ lon: 0, lat: 0, span: 0, region: [p.x, p.y] });
  for (const t of data.towns) {
    const what = t.capital ? `Capital${t.country ? ` of ${t.country}` : ''}` : `Town${t.country ? ` in ${t.country}` : ''}`;
    out.push({ name: t.name, detail: `${what}${t.port ? ' · port' : ''} · ${whole(t.population)} people`, ...at(t), rank: t.capital ? 0 : 1, size: t.population });
  }
  for (const v of data.villages ?? []) {
    out.push({ name: v.name, detail: `Village${v.country ? ` in ${v.country}` : ''} · ${whole(v.population)} people`, ...at(v), rank: 3, size: v.population });
  }
  for (const s of data.sights) {
    out.push({ name: s.name, detail: `${REGION_SIGHTS[s.kind] ?? 'Sight'} · ${s.note}${s.fine ? ' · found on this raster' : ''}`, ...at(s), rank: 2, size: s.major ? 1 : 0 });
  }
  for (const r of data.ruins ?? []) out.push({ name: r.name, detail: ruinLine(r), ...at(r), rank: 2, size: r.people ?? 0 });
  const seen = new Set(out.map((f) => f.name));
  for (const l of data.labels) {
    if (seen.has(l.name)) continue;
    seen.add(l.name);
    out.push({ name: l.name, detail: l.kind ? l.kind[0].toUpperCase() + l.kind.slice(1) : 'Place', ...at(l), rank: 1, size: 0 });
  }
  return out;
}
