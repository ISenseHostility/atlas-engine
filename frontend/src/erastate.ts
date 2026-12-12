// A state of the past as the timeline shows it: who it fought and who it
// stood with in an era, the tongues spoken then, and what its card says.
// All of it is read from what the history already tells: the era's states,
// their rulers, their towns and the events between one era and the next.
// Free of rendering, so it can be tested.

import type { CultureRow, HistoryData, HistoryEvent, RelationKind } from './api/client';
import { countryColor, cultureColor, formatPeople, toHex, type RGB } from './countries';
import { RELATION_COLOR, RELATION_NAME, type KeyItem } from './diplomacy';
import { lifespan, lostHolder } from './history';

/** How far back a quarrel is remembered, in eras. */
const LOOK_BACK = 2;

/** How two states of an era stand to each other. a and b are polity ids, a the lower. */
export interface EraRelation {
  a: number;
  b: number;
  kind: RelationKind;
  why: string;
}

const yearsText = (years: number): string => `${Math.round(years).toLocaleString('en-US')} years`;

/** The state of a polity in an era, or undefined when it held no land then. */
export const stateOf = (history: HistoryData, era: number, polity: number) => history.eras[era]?.states.find((s) => s.polity === polity);

/** The polity a value of an era's layer stands for, or 0. */
export const polityOfState = (history: HistoryData, era: number, stateId: number): number => history.eras[era]?.states.find((s) => s.id === stateId)?.polity ?? 0;

/**
 * How the states of an era stand to each other. A war, a conquest or the
 * fall of an empire told between the era before and this one makes rivals;
 * one told an era or two earlier leaves the two tense, as does a state that
 * broke away from another. States that joined hands are allies, and states
 * of one language that have no quarrel are on good terms. The latest thing
 * told of two states decides.
 */
export function eraRelations(history: HistoryData, era: number): EraRelation[] {
  const states = history.eras[era]?.states ?? [];
  const alive = new Set(states.map((s) => s.polity));
  const found = new Map<string, EraRelation>();
  const set = (x: number, y: number, kind: RelationKind, why: string) => {
    if (x === y || !alive.has(x) || !alive.has(y)) return;
    const a = Math.min(x, y);
    const b = Math.max(x, y);
    const key = `${a}/${b}`;
    if (!found.has(key)) found.set(key, { a, b, kind, why });
  };
  for (let back = 0; back <= LOOK_BACK && era - back >= 0; back++) {
    const fresh = back === 0;
    const before = fresh ? '' : `${yearsText(back * history.stepYears)} before: `;
    for (const ev of history.eras[era - back]?.events ?? []) {
      const ids = ev.polities ?? [];
      if (ids.length < 2) continue;
      switch (ev.kind) {
        case 'war':
        case 'conquest':
          set(ids[0], ids[1], fresh ? 'rival' : 'tense', before + ev.text);
          break;
        case 'split':
          set(ids[0], ids[1], 'tense', before + ev.text);
          break;
        case 'collapse':
          // The heirs of a fallen empire eye each other, and the empire, where it lives on, is their foe.
          for (let i = 1; i < ids.length; i++) {
            set(ids[0], ids[i], fresh ? 'rival' : 'tense', before + ev.text);
            for (let j = i + 1; j < ids.length; j++) set(ids[i], ids[j], 'tense', before + ev.text);
          }
          break;
        case 'unite':
          for (let i = 1; i < ids.length; i++) set(ids[0], ids[i], 'ally', before + ev.text);
          break;
        default:
          break;
      }
    }
  }
  // Kin: states of one language with no quarrel between them.
  for (let i = 0; i < states.length; i++) {
    for (let j = i + 1; j < states.length; j++) {
      const p = history.polities[states[i].polity - 1];
      const q = history.polities[states[j].polity - 1];
      if (p && q && p.culture > 0 && p.culture === q.culture) set(p.id, q.id, 'friend', 'They speak the same language.');
    }
  }
  return [...found.values()].sort((x, y) => x.a - y.a || x.b - y.b);
}

/** How a state stands in its era taken alone: at war, uneasy, among friends, or at peace. */
export function standing(relations: EraRelation[], polity: number): RelationKind {
  const own = relations.filter((r) => r.a === polity || r.b === polity);
  if (own.some((r) => r.kind === 'rival')) return 'rival';
  if (own.some((r) => r.kind === 'tense')) return 'tense';
  if (own.some((r) => r.kind === 'ally')) return 'ally';
  return 'neutral';
}

const STANDING_NAME: Record<string, string> = { rival: 'At war', tense: 'Uneasy', ally: 'In a union', neutral: 'At peace' };

const between = (relations: EraRelation[], x: number, y: number): EraRelation | undefined => relations.find((r) => r.a === Math.min(x, y) && r.b === Math.max(x, y));

/**
 * The colour of every state of an era on the Diplomacy layer, by its value in
 * the era's layer. With no state picked each is coloured by how it stands in
 * the era; with one picked, the others by how they stand to it.
 */
export function eraDiplomacyPalette(history: HistoryData, era: number, selected: number | null): Map<number, RGB> {
  const relations = eraRelations(history, era);
  const palette = new Map<number, RGB>();
  const picked = selected !== null && stateOf(history, era, selected) ? selected : null;
  for (const s of history.eras[era]?.states ?? []) {
    if (picked === null) palette.set(s.id, RELATION_COLOR[standing(relations, s.polity)]);
    else if (s.polity === picked) palette.set(s.id, RELATION_COLOR.self);
    else palette.set(s.id, RELATION_COLOR[between(relations, picked, s.polity)?.kind ?? 'none']);
  }
  return palette;
}

/** The key of the Diplomacy layer in an era. when is the era in words: "350 years ago". */
export function eraDiplomacyLegend(history: HistoryData, era: number, selected: number | null, when: string): { title: string; items: KeyItem[] } {
  const relations = eraRelations(history, era);
  const states = history.eras[era]?.states ?? [];
  const name = (polity: number) => history.polities[polity - 1]?.name ?? '';
  if (selected === null || !stateOf(history, era, selected)) {
    const count = (kind: RelationKind) => states.filter((s) => standing(relations, s.polity) === kind).length;
    const kinds: RelationKind[] = ['rival', 'tense', 'ally', 'neutral'];
    return {
      title: `Diplomacy · ${when} · from the wars and unions the history tells · click a state to see its friends and foes`,
      items: kinds.map((k) => ({ name: STANDING_NAME[k], color: toHex(RELATION_COLOR[k]), note: `${count(k)}` })).filter((item) => item.note !== '0' || item.name === 'At peace'),
    };
  }
  const own = relations.filter((r) => r.a === selected || r.b === selected);
  const count = (kind: RelationKind) => own.filter((r) => r.kind === kind).length;
  const names: Record<string, string> = { ally: 'In a union with it', friend: 'Of its language', tense: 'Uneasy', rival: 'At war with it' };
  return {
    title: `Diplomacy · ${when} · seen from ${name(selected)}`,
    items: [
      { name: name(selected), color: toHex(RELATION_COLOR.self) },
      ...(['ally', 'friend', 'tense', 'rival'] as RelationKind[]).map((k) => ({ name: names[k], color: toHex(RELATION_COLOR[k]), note: `${count(k)}` })),
      { name: 'No dealings told', color: toHex(RELATION_COLOR.none) },
    ],
  };
}

/** The readout's line for a value of an era's layer on the Diplomacy layer; null on water and on land no state holds. */
export function eraDiplomacyReadout(history: HistoryData, era: number, stateId: number, selected: number | null): string | null {
  const polity = polityOfState(history, era, stateId);
  if (!polity) return null;
  const relations = eraRelations(history, era);
  const name = (p: number) => history.polities[p - 1]?.name ?? '';
  if (selected !== null && selected !== polity && stateOf(history, era, selected)) {
    const r = between(relations, selected, polity);
    if (!r) return `${name(polity)} · no dealings told with ${name(selected)}`;
    return `${name(polity)} · ${RELATION_NAME[r.kind].toLowerCase()} to ${name(selected)}: ${r.why}`;
  }
  const foes = relations.filter((r) => (r.a === polity || r.b === polity) && r.kind === 'rival').map((r) => name(r.a === polity ? r.b : r.a));
  const how = STANDING_NAME[standing(relations, polity)].toLowerCase();
  return `${name(polity)} · ${how}${foes.length ? ` with ${foes.slice(0, 3).join(', ')}` : ''}`;
}

// ---- the tongues of an era ----------------------------------------------------

/**
 * The language a people spoke some years ago: its own, or, where it had not
 * yet branched off by then, the one it later grew out of. A culture id.
 */
export function tongueThen(culture: number, cultures: CultureRow[], years: number): number {
  let id = culture;
  for (let guard = 0; guard < cultures.length; guard++) {
    const c = cultures.find((x) => x.id === id);
    if (!c || !c.parent || !((c.splitYearsAgo ?? 0) < years)) break;
    id = c.parent;
  }
  return id;
}

/** "Old Velmic" for a tongue others have since branched from, else the language's own name. */
export function tongueName(id: number, cultures: CultureRow[], years: number): string {
  const c = cultures.find((x) => x.id === id);
  if (!c) return '';
  return cultures.some((x) => x.id !== id && tongueThen(x.id, cultures, years) === id) ? `Old ${c.name}` : c.name;
}

/** The colour of every value of the culture layer in an era: that of the tongue its people spoke then. */
export function eraTonguesPalette(cultures: CultureRow[], years: number): Map<number, RGB> {
  return new Map(cultures.map((c) => [c.id, cultureColor(tongueThen(c.id, cultures, years))]));
}

/** The key of the Languages layer in an era: the tongues of then, each with the languages that have since grown out of it and the states that spoke it. */
export function eraTonguesLegend(history: HistoryData, era: number, cultures: CultureRow[]): { id: number; name: string; color: string; note: string }[] {
  const years = history.eras[era]?.yearsAgo ?? 0;
  const rows = new Map<number, { later: string[]; speakers: number; states: number }>();
  for (const c of cultures) {
    const then = tongueThen(c.id, cultures, years);
    const row = rows.get(then) ?? { later: [], speakers: 0, states: 0 };
    if (then !== c.id) row.later.push(c.name);
    row.speakers += c.speakers;
    rows.set(then, row);
  }
  for (const s of history.eras[era]?.states ?? []) {
    const polity = history.polities[s.polity - 1];
    const row = polity && rows.get(tongueThen(polity.culture, cultures, years));
    if (row) row.states++;
  }
  return [...rows.entries()]
    .sort((x, y) => y[1].speakers - x[1].speakers)
    .map(([id, row]) => {
      const later = row.later.length ? `later also ${row.later.slice(0, 3).join(', ')}${row.later.length > 3 ? ` and ${row.later.length - 3} more` : ''}` : '';
      const states = `${row.states} ${row.states === 1 ? 'state' : 'states'}`;
      return { id, name: tongueName(id, cultures, years), color: toHex(cultureColor(id)), note: [states, later].filter(Boolean).join(' · ') };
    });
}

/** How many of today's languages had not yet branched off some years ago. */
export const unsplitThen = (cultures: CultureRow[], years: number): number => cultures.filter((c) => tongueThen(c.id, cultures, years) !== c.id).length;

/** The readout's line for a value of the culture layer in an era; null where no people lives. */
export function eraTongueReadout(cultures: CultureRow[], culture: number, years: number): string | null {
  const c = cultures.find((x) => x.id === culture);
  if (!c) return null;
  const then = tongueThen(culture, cultures, years);
  if (then === culture) return tongueName(culture, cultures, years);
  return `${tongueName(then, cultures, years)} · ${c.name} branched from it ${yearsText(c.splitYearsAgo ?? 0)} ago`;
}

// ---- the card of a state of the past ------------------------------------------------

/** A town of a state in its era. */
export interface EraTown {
  name: string;
  lon: number;
  lat: number;
  people: number;
  /** It is gone today. */
  lost?: boolean;
}

/** How one other state stands to the card's. */
export interface EraStance {
  polity: number;
  name: string;
  kind: RelationKind;
  why: string;
}

/** What the card says of a state in an era of the past. */
export interface StateFacts {
  polity: number;
  /** Its value in the era's layer. */
  stateId: number;
  name: string;
  color: string;
  yearsAgo: number;
  seat: EraTown;
  ruler: string;
  people: number;
  areaKm2: number;
  /** Its share of the land states held then, in percent. */
  heldPct: number;
  provinces: number;
  /** The tongue of its court then, and what became of that tongue. */
  language: string;
  /** "since 400 years ago", "1,200 to 850 years ago". */
  span: string;
  /** What it is today: "Today the country of Velm", or that it is gone. */
  today: string;
  /** The country of today it is, 0 for a state that is gone. */
  country: number;
  /** Its largest towns then, the seat left out, and how many it had in all with the seat. */
  towns: EraTown[];
  townCount: number;
  /** What the history tells of it between the era before and this one. */
  events: HistoryEvent[];
  stances: EraStance[];
}

/** The card of a polity in an era, or null when it held no land then. */
export function stateFacts(history: HistoryData, era: number, polity: number, cultures: CultureRow[] = [], topTowns = 6): StateFacts | null {
  const row = history.eras[era];
  const s = stateOf(history, era, polity);
  const p = history.polities[polity - 1];
  const seat = s && history.provinces[s.capital];
  if (!row || !s || !p || !seat) return null;
  const years = row.yearsAgo;
  // Its towns: those of the provinces it held, where the server says who held what.
  const towns: EraTown[] = [];
  if (row.owner && row.towns) {
    history.provinces.forEach((prov, k) => {
      const people = row.towns![k] ?? 0;
      if (row.owner![k] === polity && people > 0 && k !== s.capital) towns.push({ name: prov.name, lon: prov.lon, lat: prov.lat, people });
    });
    for (const t of history.lost ?? []) {
      if (t.from <= era && era <= t.to && lostHolder(history, era, t) === polity) towns.push({ name: t.name, lon: t.lon, lat: t.lat, people: t.peak, lost: true });
    }
    towns.sort((x, y) => y.people - x.people);
  }
  const held = row.states.reduce((sum, x) => sum + x.areaKm2, 0);
  const then = tongueThen(p.culture, cultures, years);
  const own = cultures.find((c) => c.id === p.culture);
  const language = !own ? '' : then === p.culture ? tongueName(then, cultures, years) : `${tongueName(then, cultures, years)}, from which ${own.name} later branched`;
  const relations = eraRelations(history, era);
  const order: RelationKind[] = ['rival', 'tense', 'ally', 'friend', 'neutral'];
  const stances = relations
    .filter((r) => r.a === polity || r.b === polity)
    .map((r): EraStance => {
      const other = r.a === polity ? r.b : r.a;
      return { polity: other, name: history.polities[other - 1]?.name ?? '', kind: r.kind, why: r.why };
    })
    .sort((x, y) => order.indexOf(x.kind) - order.indexOf(y.kind) || x.name.localeCompare(y.name));
  const last = history.eras.length - 1;
  const today = p.country > 0 ? `Today the country of ${p.name}` : p.to >= last ? '' : `Gone today: it held land until ${yearsText(history.eras[p.to]?.yearsAgo ?? 0)} ago`;
  return {
    polity,
    stateId: s.id,
    name: p.name,
    color: toHex(countryColor(p.color)),
    yearsAgo: years,
    seat: { name: seat.name, lon: seat.lon, lat: seat.lat, people: row.towns?.[s.capital] ?? 0 },
    ruler: s.ruler ?? '',
    people: s.people,
    areaKm2: s.areaKm2,
    heldPct: held > 0 ? (100 * s.areaKm2) / held : 0,
    provinces: s.provinces,
    language,
    span: lifespan(history, p.from, p.to),
    today,
    country: p.country,
    towns: towns.slice(0, topTowns),
    townCount: towns.length + 1,
    events: (row.events ?? []).filter((ev) => (ev.polities ?? []).includes(polity)),
    stances,
  };
}

/** The line under a state's name on its card: "350 years ago · 4.2 million people". */
export const stateLine = (f: StateFacts): string => [`${yearsText(f.yearsAgo)} ago`, f.people > 0 ? `${formatPeople(f.people)} people` : ''].filter(Boolean).join(' · ');
