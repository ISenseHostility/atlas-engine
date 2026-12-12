// Finding a place by name. Every name on the planet is in the countries
// stage's manifest; this builds one list of them and ranks it against what
// was typed. Free of rendering, so it can be tested.

import type { CityRow, CountryRow, CultureRow, DepositRow, FeatureRow, HistoryData, PlaceKind, PortRow, SightKind, SightRow } from './api/client';
import { featureExtent, formatPeople, withPortFlags } from './countries';
import { kmPerDegree } from './measure';
import { andMeaning } from './peoples';
import { depositNote } from './resources';
import { formatWhole } from './ui/probe';
import { areaIn, areaUnit, distanceText, heightText } from './units';

export interface Found {
  name: string;
  /** What it is, in a few words: "Capital of Monora · port", "River · 1,240 km". */
  detail: string;
  /** Degrees. */
  lon: number;
  lat: number;
  /** How large it is, in degrees of arc; 0 for a point such as a town. */
  span: number;
  /** For a country: its id, so its card can open. */
  country?: number;
  /** For something of the past: the era the history's timeline turns to, and the state of that era whose card opens. */
  era?: number;
  polity?: number;
  /** For something of the open region: where it lies on the region's raster, in its pixels. */
  region?: [number, number];
  /** Lower comes first among equally good matches: countries before rivers before towns. */
  rank: number;
  /** Breaks ties within a rank: people, km² or metres, larger first. */
  size: number;
}

export const PLACE_WORD: Record<PlaceKind, string> = {
  ocean: 'Ocean',
  sea: 'Sea',
  lake: 'Lake',
  river: 'River',
  range: 'Mountain range',
  desert: 'Desert',
  island: 'Island',
  continent: 'Continent',
};

export const SIGHT_WORD: Record<SightKind, string> = {
  peak: 'Summit',
  volcano: 'Volcano',
  trench: 'Ocean trench',
  waterfall: 'Waterfall',
  canyon: 'Canyon',
  strait: 'Strait',
  pass: 'Mountain pass',
  delta: 'River delta',
  lake: 'Lake',
};

/** Where each kind stands among equally good matches. */
const RANK = { country: 0, continent: 1, ocean: 1, sea: 2, range: 2, desert: 2, river: 2, lake: 3, island: 3, capital: 4, culture: 5, ruler: 5, house: 5, sight: 6, deposit: 7, city: 8, lost: 8, peak: 9, pastRuler: 10 };

const LOST_CAUSE: Record<string, string> = { dwindled: 'it dwindled away', war: 'lost in a war', disaster: 'left after a disaster', mine: 'its mine ran out', march: 'an outpost given up to the wild' };

/**
 * What the history adds to the names: who rules each country today and the
 * house they are of, who ruled the states of the past, and the towns that
 * are gone. A ruler or a town of the past carries the era to turn the
 * timeline to. Nothing from a server that names no rulers and loses no towns.
 */
export function historyFound(history: HistoryData | undefined, countries: CountryRow[] = []): Found[] {
  if (!history) return [];
  const out: Found[] = [];
  const byId = new Map(countries.map((c) => [c.id, c]));
  const years = (era: number) => formatWhole(history.eras[era]?.yearsAgo ?? 0);
  const houses = new Map<string, { names: string[]; home: CountryRow }>();
  for (const p of history.polities) {
    const home = p.country > 0 ? byId.get(p.country) : undefined;
    if (!home || !p.ruler) continue;
    out.push({ name: p.ruler, detail: `Ruler of ${home.name}${p.house ? ` · ${p.house}` : ''}`, lon: home.lon, lat: home.lat, span: 0, country: home.id, rank: RANK.ruler, size: home.population });
    if (p.house) {
      const house = houses.get(p.house) ?? { names: [], home };
      house.names.push(home.name);
      houses.set(p.house, house);
    }
  }
  for (const [name, house] of houses) {
    out.push({ name, detail: `Ruling house of ${house.names.slice(0, 3).join(', ')}`, lon: house.home.lon, lat: house.home.lat, span: 0, country: house.home.id, rank: RANK.house, size: house.home.population });
  }
  // The rulers of the past: each once for each state, with the eras they are told of.
  const told = new Map<string, { polity: number; ruler: string; first: number; last: number; capital: number }>();
  const present = history.eras.length - 1;
  history.eras.forEach((row, era) => {
    if (era >= present) return;
    for (const s of row.states) {
      // Who rules a country today is listed as its ruler already.
      const p = history.polities[s.polity - 1];
      if (!s.ruler || (p && byId.has(p.country) && s.ruler === p.ruler)) continue;
      const key = `${s.polity}/${s.ruler}`;
      const seen = told.get(key);
      if (seen) seen.last = era;
      else told.set(key, { polity: s.polity, ruler: s.ruler, first: era, last: era, capital: s.capital });
    }
  });
  for (const t of told.values()) {
    const state = history.polities[t.polity - 1];
    const seat = history.provinces[t.capital];
    if (!state || !seat) continue;
    const when = t.first === t.last ? `${years(t.last)} years ago` : `${years(t.first)} to ${years(t.last)} years ago`;
    out.push({ name: t.ruler, detail: `Ruled ${state.name} · ${when}`, lon: seat.lon, lat: seat.lat, span: 0, era: t.last, polity: t.polity, rank: RANK.pastRuler, size: t.last });
  }
  for (const t of history.lost ?? []) {
    const what = t.cause === 'mine' && t.what ? `its ${t.what} ran out` : (LOST_CAUSE[t.cause] ?? '');
    const detail = ['Lost town', `stood ${years(t.from)} to ${years(t.to)} years ago`, `${formatPeople(t.peak)} people at its height`, what].filter(Boolean).join(' · ');
    out.push({ name: t.name, detail, lon: t.lon, lat: t.lat, span: 0, era: t.to, rank: RANK.lost, size: t.peak });
  }
  return out;
}

export interface Named {
  /** The planet's radius in km; Earth's when left out. It turns km into degrees of arc. */
  radiusKm?: number;
  countries?: CountryRow[];
  cities?: CityRow[];
  features?: FeatureRow[];
  cultures?: CultureRow[];
  sights?: SightRow[];
  ports?: PortRow[];
  deposits?: DepositRow[];
}

/** Every place with a name, in no particular order. */
export function buildIndex(named: Named): Found[] {
  const world = withPortFlags(named);
  const countries = world.countries ?? [];
  const byId = new Map(countries.map((c) => [c.id, c]));
  const perDegree = kmPerDegree(world.radiusKm);
  const out: Found[] = [];
  const port = (has: boolean | undefined) => (has ? ' · port' : '');
  for (const c of countries) {
    out.push({
      name: c.name,
      detail: c.population > 0 ? `Country · ${formatPeople(c.population)} people` : 'Country',
      lon: c.labelLon,
      lat: c.labelLat,
      span: (1.4 * Math.sqrt(Math.max(c.areaKm2, 0))) / perDegree,
      country: c.id,
      rank: RANK.country,
      size: c.population,
    });
    out.push({ name: c.capital, detail: `Capital of ${c.name}${port(c.capitalPort)}${andMeaning(c.capitalMeaning)}`, lon: c.lon, lat: c.lat, span: 0, rank: RANK.capital, size: c.capitalPopulation });
  }
  for (const city of world.cities ?? []) {
    const home = byId.get(city.country);
    out.push({ name: city.name, detail: `${home ? `City in ${home.name}` : 'City'}${port(city.port)}${andMeaning(city.meaning)}`, lon: city.lon, lat: city.lat, span: 0, rank: RANK.city, size: city.population });
  }
  for (const f of world.features ?? []) {
    const area = areaIn(f.size);
    const figure = f.kind === 'river' ? distanceText(f.size) : `${area >= 1e6 ? formatPeople(area) : formatWhole(area)} ${areaUnit()}`;
    out.push({ name: f.name, detail: `${PLACE_WORD[f.kind] ?? 'Place'} · ${figure}${andMeaning(f.meaning)}`, lon: f.lon, lat: f.lat, span: featureExtent(f, world.radiusKm), rank: RANK[f.kind] ?? 3, size: f.size });
  }
  const pinned = new Set<string>();
  for (const s of world.sights ?? []) {
    pinned.add(s.name);
    out.push({ name: s.name, detail: `${SIGHT_WORD[s.kind] ?? 'Sight'} · ${s.note}${andMeaning(s.meaning)}`, lon: s.lon, lat: s.lat, span: 0, rank: RANK.sight, size: s.major ? 1 : 0 });
  }
  for (const d of world.deposits ?? []) {
    out.push({ name: d.name, detail: `Deposit · ${depositNote(d, countries)}`, lon: d.lon, lat: d.lat, span: 0, rank: RANK.deposit, size: d.richness });
  }
  for (const c of countries) {
    // A country's highest point is often a pinned summit already.
    if (!c.peak || pinned.has(c.peak.name)) continue;
    pinned.add(c.peak.name);
    out.push({
      name: c.peak.name,
      detail: `Highest point of ${c.name} · ${heightText(c.peak.height)}`,
      lon: c.peak.lon,
      lat: c.peak.lat,
      span: 0,
      rank: RANK.peak,
      size: c.peak.height,
    });
  }
  for (const culture of world.cultures ?? []) {
    // A culture has no spot of its own: it is found in the largest country that speaks its language.
    const homes = countries.filter((c) => c.culture === culture.id).sort((a, b) => b.population - a.population);
    if (!homes.length) continue;
    out.push({
      name: culture.name,
      detail: `Culture and language · ${formatPeople(culture.speakers)} speakers in ${homes.length} ${homes.length === 1 ? 'country' : 'countries'}`,
      lon: homes[0].labelLon,
      lat: homes[0].labelLat,
      span: Math.sqrt(Math.max(culture.areaKm2, 0)) / perDegree,
      rank: RANK.culture,
      size: culture.speakers,
    });
  }
  return out;
}

/** Lower case, without accents, so "monora" finds "Mónora". */
export function fold(text: string): string {
  return text
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .trim();
}

/** How well a name answers what was typed: 0 the same, 1 starts with it, 2 a later word starts with it, 3 holds it; -1 not at all. */
export function matchScore(name: string, query: string): number {
  if (name === query) return 0;
  if (name.startsWith(query)) return 1;
  const at = name.indexOf(query);
  if (at < 0) return -1;
  return /[\s'’-]/.test(name[at - 1]) ? 2 : 3;
}

/** The best matches for what was typed, best first. */
export function search(index: Found[], typed: string, limit = 8): Found[] {
  const query = fold(typed);
  if (!query) return [];
  const hits: { found: Found; score: number }[] = [];
  for (const found of index) {
    const score = matchScore(fold(found.name), query);
    if (score >= 0) hits.push({ found, score });
  }
  hits.sort((a, b) => a.score - b.score || a.found.rank - b.found.rank || b.found.size - a.found.size || a.found.name.localeCompare(b.found.name));
  return hits.slice(0, limit).map((h) => h.found);
}

/**
 * The scale to show a found place at, in screen pixels per degree: an area
 * fills about half the shorter side of the view, a town or a sight is seen
 * from close enough that its neighbours are named too.
 */
export function scaleFor(span: number, width: number, height: number): number {
  if (span <= 0) return 14;
  return Math.min(40, (0.5 * Math.min(width, height)) / span);
}
