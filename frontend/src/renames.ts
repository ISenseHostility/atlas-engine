// What the Edit tool can rename: everything on the planet that has a name,
// with the key the server knows it by, and which of them a click means. Free
// of rendering, so it can be tested.

import type { CityRow, CountryRow, CultureRow, DepositRow, FeatureRow, SightRow } from './api/client';
import { featureExtent, type LabelKind } from './countries';
import type { Thing } from './edits';
import { arc } from './measure';
import { RICH_DEPOSIT } from './resources';
import { PLACE_WORD, SIGHT_WORD } from './search';

/** Something with a name. Positions in degrees. */
export interface Named extends Thing {
  /** What the server knows it by. An older server gives none: it cannot be renamed then. */
  key?: string;
  lon: number;
  lat: number;
  /** How its name is drawn on the map. Left out for what has no spot of its own to click: a country, a culture, a country's highest point. */
  label?: LabelKind;
  /** For geography: how large it is, in degrees of arc. */
  extent?: number;
  /** For a sight or a deposit: whether it is one of the greatest. */
  major?: boolean;
  /** For a river or a range: the line its name runs along. */
  path?: [number, number][];
  /** For a country: its id. */
  country?: number;
  /** For a capital: the id of its country. */
  capitalOf?: number;
}

export interface NamedWorld {
  radiusKm?: number;
  countries?: CountryRow[];
  cities?: CityRow[];
  features?: FeatureRow[];
  cultures?: CultureRow[];
  sights?: SightRow[];
  deposits?: DepositRow[];
}

/** Everything with a name, from the countries stage's manifest. */
export function namedThings(world: NamedWorld): Named[] {
  const countries = world.countries ?? [];
  const byId = new Map(countries.map((c) => [c.id, c.name]));
  const out: Named[] = [];
  for (const c of countries) {
    out.push({ key: c.key, kind: 'Country', name: c.name, lon: c.labelLon, lat: c.labelLat, country: c.id });
    out.push({ key: c.capitalKey, kind: `Capital of ${c.name}`, name: c.capital, lon: c.lon, lat: c.lat, label: 'capital', capitalOf: c.id });
    if (c.peak) out.push({ key: c.peak.key, kind: `Highest point of ${c.name}`, name: c.peak.name, lon: c.peak.lon, lat: c.peak.lat });
  }
  for (const c of world.cities ?? []) {
    const home = byId.get(c.country);
    out.push({ key: c.key, kind: home ? `City in ${home}` : 'City', name: c.name, lon: c.lon, lat: c.lat, label: 'city' });
  }
  for (const d of world.deposits ?? []) out.push({ key: d.key, kind: 'Deposit', name: d.name, lon: d.lon, lat: d.lat, label: 'deposit', major: d.richness >= RICH_DEPOSIT });
  for (const s of world.sights ?? []) out.push({ key: s.key, kind: SIGHT_WORD[s.kind] ?? 'Sight', name: s.name, lon: s.lon, lat: s.lat, label: 'sight', major: s.major });
  for (const f of world.features ?? []) {
    out.push({
      key: f.key,
      kind: PLACE_WORD[f.kind] ?? 'Place',
      name: f.name,
      lon: f.lon,
      lat: f.lat,
      label: f.kind,
      extent: featureExtent(f, world.radiusKm),
      ...(f.path && f.path.length >= 2 ? { path: f.path } : {}),
    });
  }
  for (const c of world.cultures ?? []) {
    const home = countries.find((r) => r.culture === c.id);
    out.push({ key: c.key, kind: 'Culture', name: c.name, lon: home?.labelLon ?? 0, lat: home?.labelLat ?? 0 });
  }
  return out;
}

/** The same by key, for saying what an edit is about. The first of a key wins: a summit that is also a sight is the sight. */
export function thingsByKey(list: Named[]): Map<string, Thing> {
  const map = new Map<string, Thing>();
  for (const n of list) if (n.key && !map.has(n.key)) map.set(n.key, { kind: n.kind, name: n.name });
  return map;
}

/** What a click found. */
export interface Hit {
  thing: Named;
  /** The point of it the click came nearest: its own, or a point of the line its name runs along. Degrees. */
  lon: number;
  lat: number;
}

/**
 * The named thing nearest a point and no further than withinDeg of arc from
 * it, among those with a spot of their own that shows() lets through. A river
 * or a range is also near where its name runs. The nearest wins, and of two
 * equally near the first in the list. Null when there is none.
 */
export function namedNear(list: Named[], lon: number, lat: number, withinDeg: number, shows: (thing: Named) => boolean = () => true): Hit | null {
  let best: Hit | null = null;
  let nearest = (withinDeg * Math.PI) / 180;
  for (const thing of list) {
    if (!thing.label || !shows(thing)) continue;
    const spots: [number, number][] = thing.path ? [[thing.lon, thing.lat], ...thing.path] : [[thing.lon, thing.lat]];
    for (const [x, y] of spots) {
      const d = arc(lon, lat, x, y);
      if (d < nearest || (d === nearest && !best)) {
        nearest = d;
        best = { thing, lon: x, lat: y };
      }
    }
  }
  return best;
}
