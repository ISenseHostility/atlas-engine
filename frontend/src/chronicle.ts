// What the chronicle adds to the map: where a country comes from, what a
// town has been through, the disasters on the timeline, the ruins, the holy
// places and the pilgrims' ways, and each people's names for the months.
// Free of rendering, so it can be tested.

import type { ChronicleData, CountryRow, CultureMonths, CultureRow, Disaster, FaithRow, HolyPlace, Lineage, Ruin, TownPast } from './api/client';
import { formatPeople, type MapLabel } from './countries';
import type { Found } from './search';
import { MINORITY_MARK } from './tongues';
import { formatWhole } from './ui/probe';

/** The marks written before the name of a ruin and of a holy place. */
export const RUIN_MARK = '∴';
export const HOLY_MARK = '✦';

const DISASTER_WORD: Record<string, string> = {
  eruption: 'Eruption',
  earthquake: 'Earthquake',
  flood: 'Flood',
  storm: 'Storm',
  plague: 'Plague',
  famine: 'Famine',
};

/** "450 years ago", "within living memory" for the last half-century. */
export const agoText = (years: number): string => (years <= 0 ? 'within living memory' : years === 1 ? 'a year ago' : `${formatWhole(years)} years ago`);

/** Adds the disasters to the timeline's events, each to the era it struck before. */
export function withDisasters<E extends { kind: string; text: string; lon: number; lat: number }>(events: E[][], data: ChronicleData | undefined): E[][] {
  if (!data?.disasters.length) return events;
  return events.map((list, e) => [...list, ...(data.disasters.filter((d) => d.era === e).map((d) => ({ kind: 'disaster', text: d.text, lon: d.lon, lat: d.lat })) as E[])]);
}

/** How many disasters of each kind, the most first: "9 famines, 8 plagues". */
export function disasterCounts(disasters: Disaster[]): string {
  const counts = new Map<string, number>();
  for (const d of disasters) counts.set(d.kind, (counts.get(d.kind) ?? 0) + 1);
  return [...counts]
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
    .map(([kind, n]) => `${n} ${(DISASTER_WORD[kind] ?? kind).toLowerCase()}${n === 1 ? '' : 's'}`)
    .join(', ');
}

/** A country's lineage, or undefined where the chronicle has nothing to tell. */
export const lineageOf = (data: ChronicleData | undefined, country: number): Lineage | undefined => {
  const l = data?.lineage[country - 1];
  return l && l.text ? l : undefined;
};

/** "Broke away from Aban" and the like: how a country began, in a few words for a row of facts. */
export function originText(l: Lineage): string {
  const from = l.parentName ?? '';
  switch (l.origin) {
    case 'dawn':
      return 'One of the first states';
    case 'split':
      return `Broke away from ${from}`;
    case 'collapse':
      return `Born of the fall of ${from.replace(/^Empire/, 'the Empire')}`;
    default:
      return 'Rose on unclaimed land';
  }
}

/** The events of a country's own history as lines: "450 years ago · Sarnia broke away…", the oldest first. */
export function lineageLines(l: Lineage): { text: string; lon: number; lat: number; era: number }[] {
  return l.events.map((ev) => ({ text: `${agoText(ev.yearsAgo)} · ${ev.text}`, lon: ev.lon, lat: ev.lat, era: ev.era }));
}

const nearest = <T extends { lon: number; lat: number }>(list: T[], lonDeg: number, latDeg: number, withinDeg: number): T | null => {
  const cosLat = Math.cos((latDeg * Math.PI) / 180);
  let best: T | null = null;
  let reach = withinDeg;
  for (const item of list) {
    const dLon = ((((item.lon - lonDeg + 180) % 360) + 360) % 360) - 180;
    const d = Math.hypot(dLon * cosLat, item.lat - latDeg);
    if (d <= reach) {
      reach = d;
      best = item;
    }
  }
  return best;
};

/** The town whose past the readout tells: the nearest within reach. Degrees. */
export const townPastNear = (data: ChronicleData | undefined, lonDeg: number, latDeg: number, withinDeg = 0.8): TownPast | null =>
  data ? nearest(data.towns, lonDeg, latDeg, withinDeg) : null;

/** A town's past by its name and place, for a list of towns that does not know the chronicle's order. */
export const townPastOf = (data: ChronicleData | undefined, name: string, lon: number, lat: number): TownPast | undefined =>
  data?.towns.find((t) => t.name === name && Math.abs(t.lon - lon) < 0.01 && Math.abs(t.lat - lat) < 0.01);

/** A town's past in one line: "founded 1,650 years ago · changed hands 6 times · once the seat of Aban". */
export function townPastLine(t: TownPast): string {
  const parts = [t.ancient ? `older than the chronicle (${formatWhole(t.foundedYearsAgo)} years)` : t.foundedYearsAgo > 0 ? `founded ${agoText(t.foundedYearsAgo)}` : 'a new town'];
  const changes = t.holders.length - 1;
  if (changes > 0) parts.push(`changed hands ${changes === 1 ? 'once' : changes === 2 ? 'twice' : `${changes} times`}`);
  if (t.seatOf?.length) parts.push(`once the seat of ${t.seatOf.length > 2 ? `${t.seatOf.length} states` : t.seatOf.join(' and ')}`);
  // A town that has seen better days: a quarter larger at its height than now.
  if (t.peakPeople && t.people && t.peakYearsAgo && t.peakPeople >= 1.25 * t.people) parts.push(`${formatWhole(t.peakPeople)} people at its height, ${agoText(t.peakYearsAgo)}`);
  const struck = t.disasters?.length ?? 0;
  if (struck) parts.push(`${struck} ${struck === 1 ? 'disaster' : 'disasters'}`);
  if (t.holy) parts.push('a holy city');
  return parts.join(' · ');
}

/** The ruin or the holy place under the pointer, as a readout row; holy places only where they are drawn. */
export function relicNear(data: ChronicleData | undefined, lonDeg: number, latDeg: number, withHoly: boolean, withinDeg = 0.8): [string, string] | null {
  if (!data) return null;
  const ruin = nearest(data.ruins, lonDeg, latDeg, withinDeg);
  if (ruin) return ['Ruin', `${ruin.name} · ${ruin.note}`];
  const holy = withHoly ? nearest(data.holy, lonDeg, latDeg, withinDeg) : null;
  return holy ? ['Holy place', `${holy.name} · ${holy.note}`] : null;
}

/** The names of the ruins, and of the holy places where the faiths are shown, for the map. */
export function chronicleLabels(data: ChronicleData | undefined, withRuins: boolean, withHoly: boolean, withMinorities = false): MapLabel[] {
  if (!data) return [];
  const out: MapLabel[] = [];
  // The regions where a minority lives, on the Languages layer.
  if (withMinorities) for (const m of data.tongues?.minorities ?? []) out.push({ text: `${MINORITY_MARK} ${m.name}`, lon: m.lon, lat: m.lat, kind: 'sight', major: m.pct >= 5 });
  // A holy city is a town and has its name already; it gets its mark from a ring.
  if (withHoly) for (const p of data.holy) if (p.kind !== 'city') out.push({ text: `${HOLY_MARK} ${p.name}`, lon: p.lon, lat: p.lat, kind: 'sight', major: true });
  if (withRuins) for (const r of data.ruins) out.push({ text: `${RUIN_MARK} ${r.name}`, lon: r.lon, lat: r.lat, kind: 'sight', major: r.kind === 'seat' });
  return out;
}

/** The ruins and the holy places as things the search finds. */
export function chronicleFound(data: ChronicleData | undefined, faiths: FaithRow[] = [], countries: CountryRow[] = [], cultures: CultureRow[] = []): Found[] {
  if (!data) return [];
  const out: Found[] = data.ruins.map((r: Ruin) => ({ name: r.name, detail: `Ruin · ${r.note}`, lon: r.lon, lat: r.lat, span: 0, rank: 6, size: r.yearsAgo }));
  for (const m of data.tongues?.minorities ?? []) out.push({ name: m.name, detail: `Minority region · ${m.note}`, lon: m.lon, lat: m.lat, span: 0, rank: 6, size: m.people });
  // A dialect is found in the country that speaks it, whose card tells its words.
  for (const d of data.tongues?.dialects ?? []) {
    const home = countries.find((c) => c.id === d.country);
    if (!home || d.standard) continue;
    const language = cultures.find((c) => c.id === d.culture)?.name;
    const word = d.words[0];
    const says = word ? ` · “${word.local}” for ${word.means}` : '';
    out.push({ name: d.name, detail: `Dialect${language ? ` of ${language}` : ''} · spoken in ${home.name} by ${formatPeople(d.speakers)}${says}`, lon: home.labelLon, lat: home.labelLat, span: 0, country: home.id, rank: 5, size: d.speakers });
  }
  for (const p of data.holy as HolyPlace[]) {
    const faith = faiths[p.faith - 1]?.name;
    out.push({ name: p.name, detail: `Holy ${p.kind === 'city' ? 'city' : 'place'}${faith ? ` of ${faith}` : ''} · ${p.note}`, lon: p.lon, lat: p.lat, span: 0, rank: 6, size: 0 });
  }
  return out;
}

/** The months as a culture names them (culture 0: the one language of a world without cultures). */
export const monthsOf = (data: ChronicleData | undefined, culture: number): CultureMonths | undefined =>
  data?.months.find((m) => m.culture === culture) ?? (data?.months.length === 1 && data.months[0].culture === 0 ? data.months[0] : undefined);

/** A card row for a people's months: their names, and what the first few mean. */
export function monthsRow(m: CultureMonths | undefined, monthsInYear: number): [string, string, string][] {
  if (!m?.names.length) return [];
  const more = monthsInYear - m.names.length;
  const meanings = m.names
    .slice(0, 4)
    .map((n) => `${n.name} is “${n.meaning}”`)
    .join(', ');
  return [['Months', m.names.map((n) => n.name).join(', ') + (more > 0 ? ` and ${more} that are numbered` : ''), meanings]];
}
