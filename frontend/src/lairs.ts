// The past of a world's beasts: the lairs its monsters keep, the herds and
// crops its peoples took with them, and the kinds they hunted out. The
// server works all of it out; this file only says it. Free of rendering, so
// it can be tested.

import type { CountryRow, Lair, Species, WildlifeAt } from './api/client';
import type { MapLabel } from './countries';
import type { Found } from './search';
import { called, speciesTitle } from './wildlife';

/** The mark before a lair's name on the map. */
export const LAIR_MARK = '※';
/** The colour of a lair's ring on the map. */
export const LAIR_COLOR = '#e0705a';

const DANGER = ['', 'a nuisance', 'dangerous', 'deadly'];

/** A lair in a line: "The red dragon of Kelmar Crag · deadly · the tale". */
export function lairLine(l: Lair): string {
  const title = l.title.replace(/^./, (c) => c.toUpperCase());
  return [title, DANGER[l.danger] ?? '', l.tale].filter(Boolean).join(' · ');
}

/** A lair in a few words, for the readout, which has no room for its tale: "The grey ice wyrm of Fese Ice · deadly". */
export function lairBrief(l: Lair): string {
  const title = l.title.replace(/^./, (c) => c.toUpperCase());
  return [title, DANGER[l.danger] ?? ''].filter(Boolean).join(' · ');
}

/**
 * The names of the lairs for the map. They show from as close in as a town's
 * does: from far out a lair is its ring alone, so that a world's monsters do
 * not crowd its countries and towns off the planet.
 */
export const lairLabels = (lairs: Lair[] | undefined): MapLabel[] => (lairs ?? []).map((l) => ({ text: `${LAIR_MARK} ${l.name}`, lon: l.lon, lat: l.lat, kind: 'sight', major: false }));

/** The lairs as things the search finds, by the place and by the monster. */
export function lairsFound(lairs: Lair[] | undefined, countries: CountryRow[] = []): Found[] {
  const byId = new Map(countries.map((c) => [c.id, c.name]));
  return (lairs ?? []).map((l) => {
    const where = l.country > 0 ? (byId.get(l.country) ?? '') : 'the wild';
    const detail = ['Lair', l.title, where ? `in ${where}` : '', l.ruin ? `in the ruins of ${l.ruin}` : ''].filter(Boolean).join(' · ');
    return { name: l.name, detail, lon: l.lon, lat: l.lat, span: 0, rank: 6, size: l.danger };
  });
}

/** The lair nearest a point, within some degrees of arc; undefined for none. Degrees. */
export function lairNear(lairs: Lair[] | undefined, lonDeg: number, latDeg: number, withinDeg = 0.8): Lair | undefined {
  let best: Lair | undefined;
  let near = withinDeg;
  const cos = Math.max(0.05, Math.cos((latDeg * Math.PI) / 180));
  for (const l of lairs ?? []) {
    const dLon = ((((l.lon - lonDeg) % 360) + 540) % 360) - 180;
    const d = Math.hypot(dLon * cos, l.lat - latDeg);
    if (d <= near) {
      near = d;
      best = l;
    }
  }
  return best;
}

type Group = { heading: string; items: { text: string; title: string; danger: boolean }[] };

/** What a country's card adds to its beasts and plants: its herds, its crops, the kinds hunted out of it and the lairs in it. */
export function pastGroups(at: Pick<WildlifeAt, 'stock' | 'gone' | 'lairs'>, most = 6): Group[] {
  const item = (s: Species) => ({ text: called(s), title: speciesTitle(s), danger: false });
  const stock = at.stock ?? [];
  const out: Group[] = [
    { heading: 'Herds', items: stock.filter((s) => !s.plant).slice(0, most).map(item) },
    { heading: 'Crops', items: stock.filter((s) => s.plant).slice(0, most).map(item) },
    { heading: 'Hunted out', items: (at.gone ?? []).slice(0, most).map(item) },
    { heading: 'Lairs', items: (at.lairs ?? []).slice(0, most).map((l) => ({ text: l.title, title: lairLine(l), danger: l.danger >= 2 })) },
  ];
  return out.filter((g) => g.items.length > 0);
}

const some = (list: Species[], most: number): string => {
  const shown = list.slice(0, most).map((s) => s.common).join(', ');
  return list.length > most ? `${shown} and ${list.length - most} more` : shown;
};

/** The readout's rows for a place: what is kept there, what was hunted out of it, and the lair a traveller there hears of. */
export function pastRows(at: Pick<WildlifeAt, 'stock' | 'gone' | 'lairs'> | undefined, most = 4): [string, string][] {
  if (!at) return [];
  const rows: [string, string][] = [];
  if (at.stock?.length) rows.push(['Herds and crops', some(at.stock, most)]);
  if (at.gone?.length) rows.push(['Hunted out', some(at.gone, most)]);
  const lair = at.lairs?.[0];
  if (lair) rows.push(['Lair nearby', `${lair.title} · ${lair.tale}`]);
  return rows;
}
