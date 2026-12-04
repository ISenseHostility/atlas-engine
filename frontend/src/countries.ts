// What the views need to know about countries and the names on the map, kept
// free of rendering so it can be tested: ids, colours, the readout and legend
// texts, when borders show, which names show, which towns are ports, and the
// shape of a capital's marker.

import type { CityRow, CountryRow, CultureRow, DepositKind, DepositRow, FamilyRow, FeatureRow, PlaceKind, PortRow, SightKind, SightRow, Word } from './api/client';
import { kmPerDegree } from './measure';
import { andMeaning, glossaryLines, languageOrigin } from './peoples';
import { DEPOSIT_MARK, RICH_DEPOSIT, resourceShares, type ResourceKey } from './resources';
import { formatWhole } from './ui/probe';

/** Ids in the "country" layer that are not countries. Everything between is one. */
export const COUNTRY_WATER = 0;
export const COUNTRY_UNCLAIMED = 255;

export type RGB = [number, number, number];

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

export function hslToRGB(h: number, s: number, l: number): RGB {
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

/** Strong colours that stay apart, unlike the soft country tints. */
const CULTURE_COLORS: RGB[] = [
  [78, 121, 167],
  [242, 142, 43],
  [225, 87, 89],
  [118, 183, 178],
  [89, 161, 79],
  [237, 201, 72],
  [176, 122, 161],
  [255, 157, 167],
  [156, 117, 95],
  [31, 158, 137],
  [140, 86, 200],
  [200, 82, 150],
];

/** Colour for a culture id (1 and up): twelve fixed colours, then generated ones that alternate dark and light. */
export function cultureColor(id: number): RGB {
  const k = Math.abs(id) - 1;
  if (k >= 0 && k < CULTURE_COLORS.length) return CULTURE_COLORS[k];
  return hslToRGB((k * 0.61803398875 + 0.03) % 1, 0.6, k % 2 ? 0.42 : 0.66);
}

/** "#rrggbb" for a colour. */
export const toHex = (c: RGB): string => `#${c.map((v) => v.toString(16).padStart(2, '0')).join('')}`;

/** The readout line for a country id, or null where there is nothing to say (water). */
export function countryReadout(id: number, rows: CountryRow[]): string | null {
  if (id === COUNTRY_UNCLAIMED) return 'unclaimed';
  const row = rows.find((r) => r.id === id);
  if (!row) return null;
  return `${row.name || row.id} · ${formatWhole(row.areaKm2)} km²${people(row.population)} · habitability ${row.habitability.toFixed(2)}`;
}

/** The legend's lines. */
export function countriesLegend(stats: {
  countries?: number;
  claimedPct?: number;
  population?: number;
  roadKm?: number;
  places?: number;
  cultures?: number;
  sights?: number;
  ports?: number;
  laneKm?: number;
  deposits?: number;
}): string[] {
  const n = stats.countries ?? 0;
  const lines = [`${n} ${n === 1 ? 'country' : 'countries'}`, `${(stats.claimedPct ?? 0).toFixed(1)}% of land claimed`];
  if (stats.population) lines.push(`${formatPeople(stats.population)} people`);
  if (stats.roadKm) lines.push(`${formatWhole(stats.roadKm)} km of road`);
  if (stats.places) lines.push(`${stats.places} named places`);
  if (stats.cultures) lines.push(`${stats.cultures} ${stats.cultures === 1 ? 'culture' : 'cultures'}`);
  if (stats.sights) lines.push(`${stats.sights} sights`);
  if (stats.ports) lines.push(`${stats.ports} ${stats.ports === 1 ? 'port' : 'ports'}`);
  if (stats.laneKm) lines.push(`${formatWhole(stats.laneKm)} km of sea routes`);
  if (stats.deposits) lines.push(`${stats.deposits} ${stats.deposits === 1 ? 'deposit' : 'deposits'}`);
  return lines;
}

/**
 * The same world with every port town marked on its own row. The server says
 * which towns are ports in two ways: a flag on the row, and a list of harbours
 * that names each town by its number (the capitals in table order, then the
 * cities). After this the rows alone tell.
 */
export function withPortFlags<T extends { countries?: CountryRow[]; cities?: CityRow[]; ports?: PortRow[] | null }>(world: T): T {
  const sites = new Set((world.ports ?? []).map((p) => p.site));
  if (sites.size === 0) return world;
  const capitals = world.countries ?? [];
  return {
    ...world,
    countries: world.countries?.map((c, k) => (sites.has(k) && !c.capitalPort ? { ...c, capitalPort: true } : c)),
    cities: world.cities?.map((c, k) => (sites.has(capitals.length + k) && !c.port ? { ...c, port: true } : c)),
  };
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

export type LabelKind = 'country' | 'capital' | 'city' | 'sight' | 'deposit' | PlaceKind;

/** The mark that stands for each kind of sight, written before its name. */
export const SIGHT_MARK: Record<SightKind, string> = {
  peak: '▲',
  volcano: '▲',
  trench: '▼',
  waterfall: '◆',
  canyon: '◆',
  strait: '●',
  pass: '◆',
  delta: '●',
  lake: '●',
};

/** The anchor written before the name of a town with a harbour. \uFE0E asks for the plain glyph, not a coloured picture. */
export const PORT_MARK = '\u2693\uFE0E';

/** A name to draw on the map. Positions are in degrees. */
export interface MapLabel {
  /** What is written: the name, after its mark for a sight, a deposit or a port town. */
  text: string;
  lon: number;
  lat: number;
  kind: LabelKind;
  /** For geography: how large the thing named is, in degrees of arc. */
  extent?: number;
  /** For a sight: its kind. */
  sight?: SightKind;
  /** For a deposit: what kind of resource is dug there. */
  deposit?: DepositKind;
  /** For a sight or a deposit: whether it is one of the greatest, shown from far out. */
  major?: boolean;
  /** For a capital or a city: true when it has a harbour; its text then starts with the anchor. */
  port?: boolean;
  /** For a river or a range: the line the name runs along, [lon, lat] per vertex. Without it the name stands at its point. */
  path?: [number, number][];
}

/**
 * How large a named piece of geography is, in degrees of arc: the side of a
 * square of its area, or a river's length. radiusKm is the planet's radius:
 * the same km span more degrees on a small planet.
 */
export function featureExtent(feature: FeatureRow, radiusKm?: number): number {
  return (feature.kind === 'river' ? feature.size : Math.sqrt(Math.max(feature.size, 0))) / kmPerDegree(radiusKm);
}

/**
 * Every name on the map, most important first: countries, then the geography
 * from the largest down, the record-holding sights, the richest deposits,
 * capitals, the other sights and deposits, then cities. A town with a harbour
 * has an anchor before its name.
 */
export function mapLabels(
  rows: CountryRow[],
  cities: CityRow[],
  features: FeatureRow[] = [],
  sights: SightRow[] = [],
  radiusKm?: number,
  deposits: DepositRow[] = [],
): MapLabel[] {
  const pin = (s: SightRow): MapLabel => ({ text: `${SIGHT_MARK[s.kind]} ${s.name}`, lon: s.lon, lat: s.lat, kind: 'sight', sight: s.kind, major: s.major });
  const dig = (d: DepositRow): MapLabel => ({ text: `${DEPOSIT_MARK[d.kind] ?? '◇'} ${d.name}`, lon: d.lon, lat: d.lat, kind: 'deposit', deposit: d.kind, major: d.richness >= RICH_DEPOSIT });
  const town = (name: string, lon: number, lat: number, kind: 'capital' | 'city', port: boolean | undefined): MapLabel =>
    port ? { text: `${PORT_MARK} ${name}`, lon, lat, kind, port: true } : { text: name, lon, lat, kind };
  const places = features
    .map((f): MapLabel => ({ text: f.name, lon: f.lon, lat: f.lat, kind: f.kind, extent: featureExtent(f, radiusKm), ...(f.path && f.path.length >= 2 ? { path: f.path } : {}) }))
    .sort((a, b) => b.extent! - a.extent!);
  const digs = deposits.map(dig);
  return [
    ...rows.map((r): MapLabel => ({ text: r.name, lon: r.labelLon, lat: r.labelLat, kind: 'country' })),
    ...places,
    ...sights.filter((s) => s.major).map(pin),
    ...digs.filter((d) => d.major),
    ...rows.map((r) => town(r.capital, r.lon, r.lat, 'capital', r.capitalPort)),
    ...sights.filter((s) => !s.major).map(pin),
    ...digs.filter((d) => !d.major),
    ...cities.map((c) => town(c.name, c.lon, c.lat, 'city', c.port)),
  ];
}

/** The scale, in screen pixels per degree, from which the name of a country or town is drawn. */
const LABEL_SCALE = { country: 0, capital: 5, city: 9 };
/** The same for a sight: the greatest of each kind from far out, the rest closer in. */
const SIGHT_SCALE = { major: 2.5, other: 9 };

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
 * screen (extent is its size in degrees); a sight or a deposit by whether it
 * is a major one.
 */
export function labelShows(kind: LabelKind, pixelsPerDegree: number, extent = 0, major = false): boolean {
  if (kind === 'country' || kind === 'capital' || kind === 'city') return pixelsPerDegree >= LABEL_SCALE[kind];
  if (kind === 'sight' || kind === 'deposit') return pixelsPerDegree >= (major ? SIGHT_SCALE.major : SIGHT_SCALE.other);
  const [from, to] = PLACE_PIXELS[kind];
  const pixels = extent * pixelsPerDegree;
  return pixels >= from && pixels <= to;
}

/** Whether a name is centred on its point (an area's name) or set beside a marker (a town's, a sight's, a deposit's). */
export const labelCentred = (kind: LabelKind): boolean => kind !== 'capital' && kind !== 'city' && kind !== 'sight' && kind !== 'deposit';

/** Whether a name starts with its own mark, which is set on the point itself. */
export const labelMarked = (kind: LabelKind): boolean => kind === 'sight' || kind === 'deposit';

/** The sight within a short way of a point (degrees), for the readout: its name and its note; null when there is none. */
export function sightNear(lonDeg: number, latDeg: number, sights: SightRow[], withinDeg = 0.8): string | null {
  const cosLat = Math.cos((latDeg * Math.PI) / 180);
  let best: string | null = null;
  let nearest = withinDeg;
  for (const s of sights) {
    const dLon = ((((s.lon - lonDeg + 180) % 360) + 360) % 360) - 180;
    const d = Math.hypot(dLon * cosLat, s.lat - latDeg);
    if (d <= nearest) {
      nearest = d;
      best = `${s.name}${andMeaning(s.meaning)} · ${s.note}`;
    }
  }
  return best;
}

export interface LabelBox {
  x: number;
  y: number;
  w: number;
  h: number;
  /** Drawn faintly under everything else: it neither covers a name nor gives way to one. */
  under?: boolean;
  /** For a name that runs along a line: smaller boxes that follow it. It only covers what one of these covers. */
  parts?: { x: number; y: number; w: number; h: number }[];
}

type Rect = { x: number; y: number; w: number; h: number };
const overlap = (a: Rect, b: Rect) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

/** Which labels to draw, given their boxes in order of importance: one that would cover an earlier label is dropped. */
export function declutter(boxes: LabelBox[]): boolean[] {
  const kept: LabelBox[] = [];
  return boxes.map((b) => {
    if (b.under) return true;
    const clash = kept.some((k) => overlap(b, k) && (b.parts ?? [b]).some((p) => (k.parts ?? [k]).some((q) => overlap(p, q))));
    if (!clash) kept.push(b);
    return !clash;
  });
}

/** The capital or city within a short way of a point (degrees), for the readout, with "port" for one with a harbour; null when there is none. */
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
  const port = (has: boolean | undefined) => (has ? ' · port' : '');
  for (const r of rows) consider(r.lon, r.lat, `${r.capital}${andMeaning(r.capitalMeaning)} · capital of ${r.name}${people(r.capitalPopulation)}${port(r.capitalPort)}`);
  for (const c of cities) consider(c.lon, c.lat, `${c.name}${andMeaning(c.meaning)}${people(c.population)}${port(c.port)}`);
  return best;
}

/** A place a country's card can fly to. Degrees. */
export interface Spot {
  name: string;
  lon: number;
  lat: number;
}

/** What a country's card says, worked out from the manifest. */
export interface CountryFacts {
  id: number;
  name: string;
  color: string;
  capital: Spot & { people: number; /** What its name says, '' for a mere sound. */ meaning: string };
  people: number;
  /** Its share of everyone on the planet, in percent. */
  worldPct: number;
  /** People per km². */
  density: number;
  areaKm2: number;
  habitability: number;
  /** The language it speaks, how many speak it in all, which other countries share it, where it comes from and a few of its words. */
  language: { name: string; speakers: number; sharedWith: string[]; origin: string; words: string[] } | null;
  /** Its largest towns other than the capital, largest first, and how many it has in all. */
  cities: (Spot & { people: number })[];
  cityCount: number;
  neighbours: { id: number; name: string }[];
  landlocked: boolean;
  peak: (Spot & { height: number; range: string; meaning: string }) | null;
  river: (Spot & { km: number; totalKm: number }) | null;
  /** Its shares of the world's resources worth a mention, in percent, the largest first; null when the server sent none. */
  resources: { key: ResourceKey; pct: number }[] | null;
  /** The deposits that lie in it, the richest first; null when the server sent no deposits. */
  deposits: (Spot & { kind: DepositKind; what: string; /** The other country within reach of it, or '' when it is not disputed. */ disputedWith: string })[] | null;
  /** Its towns with a harbour, the capital first, then the largest; null when the server marks no ports. */
  ports: (Spot & { people: number })[] | null;
}

/** What a card can say beyond the tables of countries, towns and cultures. */
export interface CardExtras {
  /** Every deposit on the planet; left out when the server sent none. */
  deposits?: DepositRow[];
  /** True when the server marks ports, even if this world has none. Taken as true when any town is marked. */
  knowsPorts?: boolean;
  /** The language families and each culture's words, where the server has them. */
  families?: FamilyRow[];
  glossaries?: Word[][];
}

/**
 * The extras for countryFacts(), from the countries stage's manifest. A world
 * with no sea has no port and one with no ore no deposit: the counts in the
 * stats then say that the server looked.
 */
export function cardExtras(world: {
  deposits?: DepositRow[] | null;
  ports?: PortRow[] | null;
  stats?: Record<string, unknown>;
  families?: FamilyRow[];
  glossaries?: Word[][];
}): CardExtras {
  const counted = (key: string) => world.stats?.[key] !== undefined;
  return {
    deposits: world.deposits ?? (counted('deposits') ? [] : undefined),
    knowsPorts: world.ports != null || counted('ports'),
    families: world.families,
    glossaries: world.glossaries,
  };
}

export function countryFacts(id: number, rows: CountryRow[], cities: CityRow[] = [], cultures: CultureRow[] = [], topCities = 5, extras: CardExtras = {}): CountryFacts | null {
  const row = rows.find((r) => r.id === id);
  if (!row) return null;
  const everyone = rows.reduce((sum, r) => sum + (r.population || 0), 0);
  const own = cities.filter((c) => c.country === id).sort((a, b) => b.population - a.population);
  const culture = cultures.find((c) => c.id === row.culture);
  const byId = new Map(rows.map((r) => [r.id, r.name]));
  return {
    id,
    name: row.name,
    color: toHex(countryColor(row.color)),
    capital: { name: row.capital, lon: row.lon, lat: row.lat, people: row.capitalPopulation, meaning: row.capitalMeaning ?? '' },
    people: row.population,
    worldPct: everyone > 0 ? (100 * row.population) / everyone : 0,
    density: row.areaKm2 > 0 ? row.population / row.areaKm2 : 0,
    areaKm2: row.areaKm2,
    habitability: row.habitability,
    language: culture
      ? {
          name: culture.name,
          speakers: culture.speakers,
          sharedWith: rows.filter((r) => r.culture === culture.id && r.id !== id).map((r) => r.name),
          origin: languageOrigin(culture, cultures, extras.families),
          words: glossaryLines(extras.glossaries?.[culture.id - 1]),
        }
      : null,
    cities: own.slice(0, topCities).map((c) => ({ name: c.name, lon: c.lon, lat: c.lat, people: c.population })),
    cityCount: own.length,
    neighbours: (row.neighbours ?? []).filter((n) => byId.has(n)).map((n) => ({ id: n, name: byId.get(n)! })),
    landlocked: row.landlocked ?? false,
    peak: row.peak ? { name: row.peak.name, lon: row.peak.lon, lat: row.peak.lat, height: row.peak.height, range: row.peak.range ?? '', meaning: row.peak.meaning ?? '' } : null,
    river: row.river ? { name: row.river.name, lon: row.river.lon, lat: row.river.lat, km: row.river.km, totalKm: row.river.totalKm } : null,
    resources: row.resources ? resourceShares(row.resources) : null,
    deposits: extras.deposits
      ? extras.deposits
          .filter((d) => d.country === id)
          .sort((a, b) => b.richness - a.richness)
          .map((d) => {
            const other = d.contested?.find((c) => c !== id);
            return { name: d.name, lon: d.lon, lat: d.lat, kind: d.kind, what: d.what || d.kind, disputedWith: d.contested ? (byId.get(other ?? -1) ?? 'a neighbour') : '' };
          })
      : null,
    ports:
      extras.knowsPorts || rows.some((r) => r.capitalPort !== undefined) || cities.some((c) => c.port !== undefined)
        ? [
            ...(row.capitalPort ? [{ name: row.capital, lon: row.lon, lat: row.lat, people: row.capitalPopulation }] : []),
            ...own.filter((c) => c.port).map((c) => ({ name: c.name, lon: c.lon, lat: c.lat, people: c.population })),
          ]
        : null,
  };
}

/** "31 per km²"; one or two decimals where people are few. */
export function formatDensity(perKm2: number): string {
  return `${perKm2 >= 10 ? formatWhole(perKm2) : perKm2.toFixed(perKm2 >= 1 ? 1 : 2)} per km²`;
}

/** "Vel, Orsa and Tamin"; past three names, "Vel, Orsa and 4 others". */
export function listNames(names: string[], others = 'others'): string {
  if (names.length <= 1) return names.join('');
  if (names.length <= 3) return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
  return `${names[0]}, ${names[1]} and ${names.length - 2} ${others}`;
}
