// What the views need to know about the history, kept free of rendering so it
// can be tested: an era as rows the map's names and rings can use, its
// colours, the readout and the key, and the list for the timeline.

import type { CityRow, CountryRow, HistoryData, LostTown, Reign } from './api/client';
import { COUNTRY_UNCLAIMED, countryColor, formatPeople, listNames } from './countries';
import type { TimelineEvent } from './ui/timeline';
import { formatWhole } from './ui/probe';
import { areaText } from './units';

type RGB = [number, number, number];

/** The layer that draws an era: "era00", "era01"… */
export const eraLayer = (era: number): string => `era${String(era).padStart(2, '0')}`;

/** The eras before the present: the stops of the history's timeline. */
export const pastEras = (history: HistoryData | undefined): number => Math.max(0, (history?.eras.length ?? 0) - 1);

/** The era a timeline stop means: index of a past era, or null for the present. */
export function eraAt(history: HistoryData | undefined, index: number | null): number | null {
  return index !== null && index >= 0 && index < pastEras(history) ? index : null;
}

/**
 * An era's states as rows of the country table, for what draws countries:
 * their names, their seats' rings, the readout. Ids are those of the era's
 * layer. A seat's name is that of its town today.
 */
export function eraRows(history: HistoryData, era: number): CountryRow[] {
  const rows: CountryRow[] = [];
  for (const s of history.eras[era]?.states ?? []) {
    const polity = history.polities[s.polity - 1];
    const seat = history.provinces[s.capital];
    if (!polity || !seat) continue;
    rows.push({
      id: s.id,
      name: polity.name,
      capital: seat.name,
      lon: seat.lon,
      lat: seat.lat,
      labelLon: s.labelLon,
      labelLat: s.labelLat,
      areaKm2: s.areaKm2,
      habitability: 0,
      color: polity.color,
      population: s.people,
      capitalPopulation: history.eras[era].towns?.[s.capital] ?? 0,
      culture: polity.culture,
    });
  }
  return rows;
}

/**
 * The towns of an era that seat no state, at their size then, and the towns
 * that stood then and are gone today. None from a server that does not tell
 * the towns of the past.
 */
/**
 * Who held a town of the past in an era: the holder of its province, or for an
 * outpost in the wild the holder of the march it stood in. 0 for no one, or
 * where the server does not say who held what.
 */
export function lostHolder(history: HistoryData, era: number, town: LostTown): number {
  const row = history.eras[era];
  if (!row) return 0;
  if (town.cause === 'march' && history.marches && row.marches) {
    const m = history.marches.findIndex((march) => march.name === town.name);
    if (m >= 0) return row.marches[m] ?? 0;
  }
  return row.owner?.[town.province] ?? 0;
}

export function eraTowns(history: HistoryData, era: number): CityRow[] {
  const row = history.eras[era];
  if (!row?.towns) return [];
  const seats = new Set(row.states.map((s) => s.capital));
  const towns: CityRow[] = [];
  history.provinces.forEach((p, k) => {
    const people = row.towns![k] ?? 0;
    if (people > 0 && !seats.has(k)) towns.push({ name: p.name, lon: p.lon, lat: p.lat, country: 0, population: people });
  });
  for (const t of history.lost ?? []) {
    if (t.from <= era && era <= t.to) towns.push({ name: t.name, lon: t.lon, lat: t.lat, country: 0, population: t.peak });
  }
  return towns;
}

/** How many towns stand in an era, seats and lost towns among them; null from a server that does not tell. */
export function eraTownCount(history: HistoryData, era: number): number | null {
  const row = history.eras[era];
  if (!row?.towns) return null;
  return row.towns.filter((n) => n > 0).length + (history.lost ?? []).filter((t) => t.from <= era && era <= t.to).length;
}

/** The colour of each state of an era, by its id in the era's layer. */
export function eraPalette(history: HistoryData, era: number): Map<number, RGB> {
  const palette = new Map<number, RGB>();
  for (const s of history.eras[era]?.states ?? []) {
    const polity = history.polities[s.polity - 1];
    if (polity) palette.set(s.id, countryColor(polity.color));
  }
  return palette;
}

/**
 * The colours the history gives today's countries, by country id. They differ
 * from the countries' own only where two countries that never touch today
 * bordered each other in the past.
 */
export function presentPalette(history: HistoryData): Map<number, RGB> {
  const palette = new Map<number, RGB>();
  for (const p of history.polities) if (p.country > 0) palette.set(p.country, countryColor(p.color));
  return palette;
}

/** The share of the land a state holds, in percent. */
function landShare(history: HistoryData, areaKm2: number): number {
  const land = history.provinces.reduce((sum, p) => sum + p.areaKm2, 0);
  return land > 0 ? (100 * areaKm2) / land : 0;
}

/** The readout line for an id of an era's layer, or null where there is nothing to say (water). */
export function eraReadout(history: HistoryData, era: number, id: number): string | null {
  if (id === COUNTRY_UNCLAIMED) return 'held by no state';
  const s = history.eras[era]?.states.find((r) => r.id === id);
  const polity = s && history.polities[s.polity - 1];
  if (!s || !polity) return null;
  const seat = history.provinces[s.capital];
  return [polity.name, areaText(s.areaKm2), seat ? `seat ${seat.name}` : '', s.ruler ?? '', lifespan(history, polity.from, polity.to)].filter(Boolean).join(' · ');
}

/** "Queen Ysa III" and "House of Velm · the 34th ruler": the card's row for who rules a country today. Null from a server that names no rulers. */
export function rulerRow(history: HistoryData | undefined, country: number): [string, string] | null {
  const polity = history?.polities[country - 1];
  if (!polity?.ruler) return null;
  const n = polity.reigns ?? 0;
  const nth = n > 1 ? `the ${ordinal(n)} ruler` : n === 1 ? 'the first ruler' : '';
  return [polity.ruler, [polity.house ?? 'Chosen, not born to it', nth].filter(Boolean).join(' · ')];
}

/** 1st, 2nd, 23rd, 112th. */
export function ordinal(n: number): string {
  const tens = n % 100;
  const end = tens >= 11 && tens <= 13 ? 'th' : (['th', 'st', 'nd', 'rd'][n % 10] ?? 'th');
  return `${formatWhole(n)}${end}`;
}

/** One line of a reign list: "Queen Ysa III the Conqueror · 420 to 398 years ago · conquered Senar". */
export function reignLine(r: Reign): string {
  const who = `${r.title} ${r.name}${r.epithet ? ` ${r.epithet}` : ''}`;
  const when = r.toYearsAgo <= 0 ? `since ${formatWhole(r.fromYearsAgo)} years ago` : `${formatWhole(r.fromYearsAgo)} to ${formatWhole(r.toYearsAgo)} years ago`;
  return [who, when, ...(r.deeds ?? [])].join(' · ');
}

/** A reign list cut into its houses, in order: each house with the reigns under it. */
export function byHouse(reigns: Reign[]): { house: string; reigns: Reign[] }[] {
  const out: { house: string; reigns: Reign[] }[] = [];
  for (const r of reigns) {
    const house = r.house ?? '';
    if (!out.length || out[out.length - 1].house !== house) out.push({ house, reigns: [] });
    out[out.length - 1].reigns.push(r);
  }
  return out;
}

/** "for 350 years", "from 1,200 to 850 years ago", "since 400 years ago" — the run of eras a state held land. */
export function lifespan(history: HistoryData, from: number, to: number): string {
  const ago = (era: number) => history.eras[era]?.yearsAgo ?? 0;
  const last = history.eras.length - 1;
  if (from >= last) return `risen in the last ${formatWhole(history.stepYears)} years`;
  if (to >= last) return from <= 0 ? 'since the first states' : `since ${formatWhole(ago(from))} years ago`;
  if (from <= 0) return `until ${formatWhole(ago(to))} years ago`;
  return `${formatWhole(ago(from))} to ${formatWhole(ago(to))} years ago`;
}

/** The key's lines for an era: how many states, the largest, and its empires. */
export function eraLegend(history: HistoryData, era: number): string[] {
  const states = history.eras[era]?.states ?? [];
  const n = states.length;
  const lines = [n === 0 ? 'No states yet' : `${n} ${n === 1 ? 'state' : 'states'}`];
  const largest = [...states].sort((a, b) => b.areaKm2 - a.areaKm2)[0];
  if (largest) {
    const polity = history.polities[largest.polity - 1];
    lines.push(`Largest: ${polity?.name ?? '?'}, ${landShare(history, largest.areaKm2).toFixed(1)}% of the land`);
  }
  const empires = states.map((s) => history.polities[s.polity - 1]).filter((p) => p?.empire);
  if (empires.length) lines.push(`${empires.length === 1 ? 'Empire' : 'Empires'}: ${listNames(empires.map((p) => p.name.replace(/^Empire of /, '')))}`);
  const held = states.reduce((sum, s) => sum + s.areaKm2, 0);
  lines.push(`${landShare(history, held).toFixed(0)}% of today's countries' land held`);
  const row = history.eras[era];
  const people = states.reduce((sum, s) => sum + s.people, 0);
  const towns = eraTownCount(history, era);
  if (row?.people !== undefined && towns !== null) {
    // The people and the towns of the time.
    if (row.people > 0) lines.push(`${formatPeople(row.people)} people in ${towns} ${towns === 1 ? 'town' : 'towns'} and the land around`);
  } else if (people > 0) {
    lines.push(`Land where ${formatPeople(people)} live today`);
  }
  return lines;
}

/** The polities whose flags the key shows for an era: its largest states, at most n of them. */
export function eraFlags(history: HistoryData, era: number, n = 8): { id: number; name: string }[] {
  const states = [...(history.eras[era]?.states ?? [])].sort((a, b) => b.areaKm2 - a.areaKm2).slice(0, n);
  return states.map((s) => ({ id: s.polity, name: history.polities[s.polity - 1]?.name ?? '' }));
}

/** What the timeline needs: years ago of each past era, a note per stop (the present last), and what happened at each. */
export function timelineEras(history: HistoryData | undefined): { years: number[]; notes: string[]; events: TimelineEvent[][] } {
  if (!history || history.eras.length < 2) return { years: [], notes: [], events: [] };
  const eras = history.eras;
  const count = (n: number) => `${n} ${n === 1 ? 'state' : 'states'}`;
  return {
    years: eras.slice(0, -1).map((e) => e.yearsAgo),
    notes: eras.map((e) => count(e.states.length)),
    events: eras.map((e) => (e.events ?? []).map((ev) => ({ kind: ev.kind, text: ev.text, lon: ev.lon, lat: ev.lat }))),
  };
}
